package crypt

import (
	"crypto/cipher"
	"crypto/rand"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/nacl/box"
	"golang.org/x/text/unicode/norm"
)

// A lock keeps chosen notes closed in a vault that is open. Its key is random; its password opens one copy of the key, and the private half that comes from the lock recovery key opens another. Whoever has the public half can add a copy for the recovery key without knowing it.

// NewLockKey makes the key of a new lock.
func NewLockKey() []byte { return random(KeySize) }

// LockPasswordKey is what wraps a lock's key under its password.
func LockPasswordKey(password string, k KDF) ([]byte, error) {
	if err := k.check(); err != nil {
		return nil, err
	}
	master := argon2.IDKey([]byte(norm.NFC.String(password)), k.Salt, k.Time, k.Memory, k.Threads, KeySize)
	defer clear(master)
	return derive(master, "selenote/v1/lock/password/wrap"), nil
}

func lockKeyContext(lock string) []byte { return []byte("selenote/v1/lock-key/" + lock) }

// WrapLockKey seals the key of the lock that lock names.
func WrapLockKey(wrap, key []byte, lock string) []byte {
	return seal(newAEAD(wrap), key, lockKeyContext(lock))
}

func UnwrapLockKey(wrap, wrapped []byte, lock string) ([]byte, error) {
	key, err := open(newAEAD(wrap), wrapped, lockKeyContext(lock))
	if err != nil || len(key) != KeySize {
		return nil, ErrOpen
	}
	return key, nil
}

func lockRecoveryPair(recovery string) (public, private *[KeySize]byte, err error) {
	raw, err := readRecovery(recovery)
	if err != nil {
		return nil, nil, err
	}
	private = (*[KeySize]byte)(derive(raw, "selenote/v1/lock/recovery/box"))
	pub, err := curve25519.X25519(private[:], curve25519.Basepoint)
	if err != nil {
		return nil, nil, err
	}
	return (*[KeySize]byte)(pub), private, nil
}

// LockRecoveryPublic is the half of a lock recovery key that seals copies for it.
func LockRecoveryPublic(recovery string) ([]byte, error) {
	public, _, err := lockRecoveryPair(recovery)
	if err != nil {
		return nil, err
	}
	return public[:], nil
}

// SealLockKey seals a lock's key, with the lock's name, for the owner of the recovery key.
func SealLockKey(public, key []byte, lock string) ([]byte, error) {
	if len(public) != KeySize {
		return nil, ErrOpen
	}
	return box.SealAnonymous(nil, append(append([]byte{}, key...), lockKeyContext(lock)...), (*[KeySize]byte)(public), rand.Reader)
}

func OpenLockKey(recovery string, sealed []byte, lock string) ([]byte, error) {
	public, private, err := lockRecoveryPair(recovery)
	if err != nil {
		return nil, err
	}
	plain, ok := box.OpenAnonymous(nil, sealed, public, private)
	if !ok || len(plain) < KeySize || string(plain[KeySize:]) != string(lockKeyContext(lock)) {
		return nil, ErrOpen
	}
	return plain[:KeySize], nil
}

// LockBox seals what is under a lock. That is then sealed again as everything in the vault is.
type LockBox struct {
	lock                string
	text, files, public cipher.AEAD
}

func NewLockBox(key []byte, lock string) *LockBox {
	return &LockBox{lock: lock, text: newAEAD(derive(key, "selenote/v1/lock/text")), files: newAEAD(derive(key, "selenote/v1/lock/files")), public: newAEAD(derive(key, "selenote/v1/lock/public"))}
}

func (b *LockBox) context(kind, name string) []byte {
	return []byte("selenote/v1/locked-" + kind + "/" + b.lock + "/" + name)
}

// SealText encrypts a note's text. name is random and stays with it: the note's own ID changes when it is copied, also by versions that know no locks.
func (b *LockBox) SealText(name string, plain []byte) []byte {
	return seal(b.text, pad(plain), b.context("text", name))
}

func (b *LockBox) OpenText(name string, sealed []byte) ([]byte, error) {
	padded, err := open(b.text, sealed, b.context("text", name))
	if err != nil {
		return nil, err
	}
	return unpad(padded)
}

// SealFile encrypts an attachment, whose name is random too.
func (b *LockBox) SealFile(name string, plain []byte) []byte {
	return seal(b.files, plain, b.context("file", name))
}

func (b *LockBox) OpenFile(name string, sealed []byte) ([]byte, error) {
	return open(b.files, sealed, b.context("file", name))
}

// SealPublic keeps the recovery key's public half where only an open lock reads or replaces it. Else whoever has the vault open could put a half of their own there.
func (b *LockBox) SealPublic(public []byte) []byte {
	return seal(b.public, public, b.context("public", ""))
}

func (b *LockBox) OpenPublic(sealed []byte) ([]byte, error) {
	return open(b.public, sealed, b.context("public", ""))
}
