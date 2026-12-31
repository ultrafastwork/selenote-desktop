package crypt

import (
	"bytes"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

const id = "0123456789abcdef0123456789abcdef"

func TestNoteIsBoundToIDAndRevision(t *testing.T) {
	b := NewBox(NewVaultKey())
	sealed := b.SealNote(id, 3, []byte("secret"))
	if got, err := b.OpenNote(id, 3, sealed); err != nil || string(got) != "secret" {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := b.OpenNote(id, 4, sealed); err != ErrOpen {
		t.Fatal("opened under another revision")
	}
	if _, err := b.OpenNote(strings.Repeat("0", 32), 3, sealed); err != ErrOpen {
		t.Fatal("opened under another id")
	}
	if _, err := NewBox(NewVaultKey()).OpenNote(id, 3, sealed); err != ErrOpen {
		t.Fatal("opened with another key")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := b.OpenNote(id, 3, sealed); err != ErrOpen {
		t.Fatal("opened after a change")
	}
	if _, err := b.OpenNote(id, 3, nil); err != ErrOpen {
		t.Fatal("opened nothing")
	}
}

func TestFileIsBoundToID(t *testing.T) {
	key := NewVaultKey()
	b := NewBox(key)
	sealed := b.SealFile(id, []byte("scan"))
	if got, err := b.OpenFile(id, sealed); err != nil || string(got) != "scan" {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := b.OpenFile(strings.Repeat("0", 32), sealed); err != ErrOpen {
		t.Fatal("opened under another id")
	}
	if _, err := b.OpenNote(id, 1, sealed); err != ErrOpen {
		t.Fatal("a file opened as a note")
	}
}

func TestDeviceName(t *testing.T) {
	b := NewBox(NewVaultKey())
	size := len(b.SealDevice(""))
	for _, name := range []string{"", "LAPTOP", "Ada's \u7535\u8111", strings.Repeat("x", 200)} {
		sealed := b.SealDevice(name)
		if got, err := b.OpenDevice(sealed); err != nil || got != name || len(sealed) != size {
			t.Errorf("%q comes back as %q in %d bytes, not %d: %v", name, got, len(sealed), size, err)
		}
	}
	long := b.SealDevice(strings.Repeat("\u7535", 90))
	if got, err := b.OpenDevice(long); err != nil || got != strings.Repeat("\u7535", 66) || len(long) != size {
		t.Errorf("a long name comes back as %q, %v", got, err)
	}
	if _, err := NewBox(NewVaultKey()).OpenDevice(long); err != ErrOpen {
		t.Error("opened with another key")
	}
	if _, err := b.OpenDevice(b.SealNote(id, 1, []byte("a note"))); err != ErrOpen {
		t.Error("a note opened as a name")
	}
	if _, err := b.OpenDevice(nil); err != ErrOpen {
		t.Error("opened nothing")
	}
}

// TestKnownBox keeps the labels of what vaults and servers hold from changing by accident, which would make it unreadable.
func TestKnownBox(t *testing.T) {
	key := bytes.Repeat([]byte{7}, KeySize)
	b := NewBox(key)
	for label, open := range map[string]func([]byte) ([]byte, error){
		"notes selenote/v1/note/" + id + "/3": func(s []byte) ([]byte, error) { return b.OpenNote(id, 3, s) },
		"files selenote/v1/file/" + id:        func(s []byte) ([]byte, error) { return b.OpenFile(id, s) },
		"local account":                       func(s []byte) ([]byte, error) { return b.OpenLocal("account", s) },
		"devices selenote/v1/device":          func(s []byte) ([]byte, error) { n, err := b.OpenDevice(s); return []byte(n), err },
	} {
		name, context, _ := strings.Cut(label, " ")
		plain := pad([]byte("known"))
		if name == "local" {
			plain = []byte("known")
		}
		// What is written here must not come from the code that it checks.
		k, err := hkdf.Key(sha256.New, key, nil, "selenote/v1/"+name, KeySize)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := open(seal(newAEAD(k), plain, []byte(context))); err != nil || string(got) != "known" {
			t.Errorf("%s gives %q, %v", label, got, err)
		}
	}
}

func TestPaddingHidesLength(t *testing.T) {
	b := NewBox(NewVaultKey())
	if x, y := len(b.SealNote(id, 1, nil)), len(b.SealNote(id, 1, make([]byte, 252))); x != y {
		t.Fatalf("sizes %d and %d differ", x, y)
	}
	for _, n := range []int{0, 1, 251, 252, 253, 5000} {
		plain := bytes.Repeat([]byte{7}, n)
		got, err := b.OpenNote(id, 1, b.SealNote(id, 1, plain))
		if err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("%d bytes did not come back: %v", n, err)
		}
	}
}

func TestPasswordKeys(t *testing.T) {
	k := NewKDF()
	a, err := PasswordKeys("caf\u00e9", k)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := PasswordKeys("cafe\u0301", k)
	if !bytes.Equal(a.Auth, b.Auth) {
		t.Fatal("the same password composed differently gives other keys")
	}
	if bytes.Equal(a.Auth, a.Wrap) {
		t.Fatal("the login key would open the vault")
	}
	k.Memory = 1024
	if _, err := PasswordKeys("x", k); err != ErrWeakKDF {
		t.Fatal("accepted a weak KDF")
	}
}

// TestKnownKeys keeps the derivation from changing by accident, which would lock people out of their vaults.
func TestKnownKeys(t *testing.T) {
	k := KDF{Salt: []byte("0123456789abcdef"), Time: 3, Memory: 64 << 10, Threads: 4}
	a, err := PasswordKeys("correct horse battery staple", k)
	if err != nil {
		t.Fatal(err)
	}
	r, err := RecoveryKeys("AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA")
	if err != nil {
		t.Fatal(err)
	}
	got := []string{hex.EncodeToString(a.Auth), hex.EncodeToString(a.Wrap), hex.EncodeToString(r.Auth), hex.EncodeToString(r.Wrap)}
	for i := range got {
		if got[i] != knownKeys[i] {
			t.Errorf("key %d = %s, want %s", i, got[i], knownKeys[i])
		}
	}
}

func TestRecoveryKey(t *testing.T) {
	r := NewRecoveryKey()
	if len(r) != 39 {
		t.Fatalf("recovery key %q has %d characters", r, len(r))
	}
	a, err := RecoveryKeys(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := RecoveryKeys(" " + strings.ToLower(strings.ReplaceAll(r, "-", " ")) + "\n")
	if err != nil || !bytes.Equal(a.Wrap, b.Wrap) {
		t.Fatalf("a recovery key typed loosely gives other keys: %v", err)
	}
	vault := NewVaultKey()
	got, err := UnwrapVaultKey(a.Wrap, WrapVaultKey(a.Wrap, vault))
	if err != nil || !bytes.Equal(got, vault) {
		t.Fatalf("unwrap: %v", err)
	}
	if _, err := UnwrapVaultKey(a.Auth, WrapVaultKey(a.Wrap, vault)); err != ErrOpen {
		t.Fatal("the login key opened the vault")
	}
	for _, bad := range []string{"", "AAAA", r + "A", "????"} {
		if _, err := RecoveryKeys(bad); err != ErrRecovery {
			t.Errorf("accepted %q", bad)
		}
	}
}

// knownKeys are the login and wrapping keys of the password, then those of the recovery key.
var knownKeys = [4]string{
	"e6be9643a2b8a311b8b118f7b4eb0036d0231e4936a70ed32aae8e869d90f1c0",
	"a60df95e356571a5f98c2afa5b2dd316fa08c88f320f4f333ef7c3d9fcee0665",
	"e0aca821d7ffdfc1a16a3bd38d7458fce57087a767fd5cba8026e5c2165ae9ca",
	"69fb9b7e7dfb7ed6283f9f45d055bfd4649575df7b9150f53938b81603236f06",
}
