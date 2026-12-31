// Package crypt holds every cryptographic step Selenote takes. The design is described in .agents/docs/encryption.md: change that file with this one.
package crypt

import (
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/text/unicode/norm"
)

const (
	KeySize      = 32
	saltSize     = 16
	recoverySize = 20 // 160 bits, 32 characters in base32
	padTo        = 256
)

var (
	// ErrOpen says that a key is wrong or that the data was changed: the two cannot be told apart.
	ErrOpen     = errors.New("crypt: wrong key or damaged data")
	ErrWeakKDF  = errors.New("crypt: key derivation settings are outside the accepted range")
	ErrRecovery = errors.New("crypt: not a recovery key")
)

// KDF is how a password becomes keys. It is not secret.
type KDF struct {
	Salt    []byte `json:"salt"`
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory_kib"`
	Threads uint8  `json:"threads"`
}

// The Argon2id settings of new vaults, which are also the least a server may ask for. The server's prelogin decoy uses the same numbers.
const (
	kdfTime    = 3
	kdfMemory  = 64 << 10
	kdfThreads = 4
)

func NewKDF() KDF {
	return KDF{Salt: random(saltSize), Time: kdfTime, Memory: kdfMemory, Threads: kdfThreads}
}

// check refuses settings weaker than a new vault's, which a hostile server could send to make the login key easy to attack, and ones that would exhaust the machine.
func (k KDF) check() error {
	if len(k.Salt) != saltSize || k.Time < kdfTime || k.Time > 20 || k.Memory < kdfMemory || k.Memory > 1<<20 || k.Threads < 1 {
		return ErrWeakKDF
	}
	return nil
}

// Keys come from a password or a recovery key. Auth proves knowledge of it to the server; Wrap opens the vault key and never leaves the device.
type Keys struct {
	Auth, Wrap []byte
}

func PasswordKeys(password string, k KDF) (Keys, error) {
	if err := k.check(); err != nil {
		return Keys{}, err
	}
	// The same password typed on another system may be composed differently.
	master := argon2.IDKey([]byte(norm.NFC.String(password)), k.Salt, k.Time, k.Memory, k.Threads, KeySize)
	defer clear(master)
	return Keys{Auth: derive(master, "selenote/v1/password/auth"), Wrap: derive(master, "selenote/v1/password/wrap")}, nil
}

var recoveryEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewRecoveryKey returns a random recovery key as people write it down.
func NewRecoveryKey() string {
	s := recoveryEncoding.EncodeToString(random(recoverySize))
	var groups []string
	for i := 0; i < len(s); i += 4 {
		groups = append(groups, s[i:i+4])
	}
	return strings.Join(groups, "-")
}

func RecoveryKeys(recovery string) (Keys, error) {
	raw, err := readRecovery(recovery)
	if err != nil {
		return Keys{}, err
	}
	return Keys{Auth: derive(raw, "selenote/v1/recovery/auth"), Wrap: derive(raw, "selenote/v1/recovery/wrap")}, nil
}

// readRecovery reads a recovery key as people write it.
func readRecovery(recovery string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case '-', ' ', '\t', '\r', '\n':
			return -1
		case '0': // base32 has no 0, 1 or 8, which are misread letters
			return 'O'
		case '1':
			return 'I'
		case '8':
			return 'B'
		}
		return r
	}, strings.ToUpper(recovery))
	raw, err := recoveryEncoding.DecodeString(clean)
	// The decoder lets a stray last character pass, so the length is checked too.
	if err != nil || len(raw) != recoverySize || len(clean) != recoveryEncoding.EncodedLen(recoverySize) {
		return nil, ErrRecovery
	}
	return raw, nil
}

func NewVaultKey() []byte { return random(KeySize) }

const wrapContext = "selenote/v1/vault-key"

func WrapVaultKey(wrap, vaultKey []byte) []byte {
	return seal(newAEAD(wrap), vaultKey, []byte(wrapContext))
}

func UnwrapVaultKey(wrap, wrapped []byte) ([]byte, error) {
	key, err := open(newAEAD(wrap), wrapped, []byte(wrapContext))
	if err != nil || len(key) != KeySize {
		return nil, ErrOpen
	}
	return key, nil
}

// Box seals what a vault keeps, under keys derived from the vault key.
type Box struct {
	notes, files, local, devices cipher.AEAD
}

func NewBox(vaultKey []byte) *Box {
	return &Box{notes: newAEAD(derive(vaultKey, "selenote/v1/notes")), files: newAEAD(derive(vaultKey, "selenote/v1/files")), local: newAEAD(derive(vaultKey, "selenote/v1/local")),
		devices: newAEAD(derive(vaultKey, "selenote/v1/devices"))}
}

// SealNote encrypts revision rev of the note id. The id and the revision are bound to it, so a server can neither swap two notes nor pass an old revision off as a new one.
func (b *Box) SealNote(id string, rev int64, plain []byte) []byte {
	return seal(b.notes, pad(plain), noteContext(id, rev))
}

func (b *Box) OpenNote(id string, rev int64, sealed []byte) ([]byte, error) {
	padded, err := open(b.notes, sealed, noteContext(id, rev))
	if err != nil {
		return nil, err
	}
	return unpad(padded)
}

// SealFile encrypts the attachment id. A file never changes, so it has no revision.
func (b *Box) SealFile(id string, plain []byte) []byte {
	return seal(b.files, pad(plain), fileContext(id))
}

func (b *Box) OpenFile(id string, sealed []byte) ([]byte, error) {
	padded, err := open(b.files, sealed, fileContext(id))
	if err != nil {
		return nil, err
	}
	return unpad(padded)
}

func fileContext(id string) []byte { return []byte("selenote/v1/file/" + id) }

// maxDevice keeps the sealed names of all devices equally long.
const maxDevice = 200

const deviceContext = "selenote/v1/device"

// SealDevice encrypts the name of a device, cut to a length that no name should need.
func (b *Box) SealDevice(name string) []byte {
	for len(name) > maxDevice {
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	return seal(b.devices, pad([]byte(name)), []byte(deviceContext))
}

func (b *Box) OpenDevice(sealed []byte) (string, error) {
	padded, err := open(b.devices, sealed, []byte(deviceContext))
	if err != nil {
		return "", err
	}
	name, err := unpad(padded)
	return string(name), err
}

// SealLocal encrypts what stays on this device: settings and old versions of notes.
func (b *Box) SealLocal(name string, plain []byte) []byte {
	return seal(b.local, plain, []byte(name))
}

func (b *Box) OpenLocal(name string, sealed []byte) ([]byte, error) {
	return open(b.local, sealed, []byte(name))
}

func noteContext(id string, rev int64) []byte {
	return []byte("selenote/v1/note/" + id + "/" + strconv.FormatInt(rev, 10))
}

// pad hides a note's exact length by filling it up to a multiple of padTo.
func pad(b []byte) []byte {
	n := (4 + len(b) + padTo - 1) / padTo * padTo
	out := make([]byte, n)
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	copy(out[4:], b)
	return out
}

func unpad(b []byte) ([]byte, error) {
	if len(b) < 4 {
		return nil, ErrOpen
	}
	n := binary.BigEndian.Uint32(b)
	if uint64(n) > uint64(len(b)-4) {
		return nil, ErrOpen
	}
	return b[4 : 4+n], nil
}

func seal(a cipher.AEAD, plain, context []byte) []byte {
	nonce := make([]byte, a.NonceSize(), a.NonceSize()+len(plain)+a.Overhead())
	rand.Read(nonce)
	return a.Seal(nonce, nonce, plain, context)
}

func open(a cipher.AEAD, sealed, context []byte) ([]byte, error) {
	if len(sealed) < a.NonceSize() {
		return nil, ErrOpen
	}
	plain, err := a.Open(nil, sealed[:a.NonceSize()], sealed[a.NonceSize():], context)
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}

func newAEAD(key []byte) cipher.AEAD {
	a, err := chacha20poly1305.NewX(key)
	if err != nil {
		panic(err) // only for a key of the wrong size
	}
	return a
}

func derive(secret []byte, info string) []byte {
	key, err := hkdf.Expand(sha256.New, extract(secret), info, KeySize)
	if err != nil {
		panic(err)
	}
	return key
}

func extract(secret []byte) []byte {
	prk, err := hkdf.Extract(sha256.New, secret, nil)
	if err != nil {
		panic(err)
	}
	return prk
}

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}
