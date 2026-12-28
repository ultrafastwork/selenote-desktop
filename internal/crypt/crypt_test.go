package crypt

import (
	"bytes"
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
	"401001aa212d30c4d6912ddb2819e592f2942c9c19890e6f8e85d9451c3a14e4",
	"32d758d4881b16ea3acee932fcde71b226c07723a0fa62fd215f6f82bc2091f3",
	"f7a5734764aaee94a535c7c709e280ea64d18a1c9e0a79df7341a39166eadf4b",
	"958c84539ef3a40d3bfbccca8bedd06203deb55829a76f2f5c1fee1329b7d22a",
}
