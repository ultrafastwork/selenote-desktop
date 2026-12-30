package crypt

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// TestKnownLockKeys guards how the keys of locks come to be: a change would leave every locked note closed for good.
func TestKnownLockKeys(t *testing.T) {
	kdf := KDF{Salt: bytes.Repeat([]byte{7}, saltSize), Time: kdfTime, Memory: kdfMemory, Threads: kdfThreads}
	wrap, err := LockPasswordKey("correct horse battery", kdf)
	if err != nil {
		t.Fatal(err)
	}
	public, err := LockRecoveryPublic("AAAA-BBBB-CCCC-DDDD-EEEE-FFFF-GGGG-HHHH")
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{9}, KeySize)
	for name, c := range map[string]struct {
		got  []byte
		want string
	}{
		"password": {wrap, "6814e1031d34cc9190deb7beb4f8df130bc10202029b68fc9f914d906cb04df0"},
		"recovery": {public, "0fa240e3758aa5ccf83fd4b00034f0ee0378c5aeea479a62decadbf6a927be0d"},
		"text":     {derive(key, "selenote/v1/lock/text"), "ceb998228d2958388b8559086472e4a87290e29c59ea50260cd38d33be419fb2"},
		"files":    {derive(key, "selenote/v1/lock/files"), "68ed99f650c7fdc24c93f5328747a9eb1bac278213533491ec5741903a09b559"},
		"public":   {derive(key, "selenote/v1/lock/public"), "15eb9bc487dc0051a5d768a90756579103510285e9ffa5260435968e91adc2cb"},
	} {
		if got := hex.EncodeToString(c.got); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	keys, err := PasswordKeys("correct horse battery", kdf)
	if err != nil || bytes.Equal(keys.Wrap, wrap) || bytes.Equal(keys.Auth, wrap) {
		t.Error("a lock's password makes the same key as a vault's")
	}
}

func TestLockKey(t *testing.T) {
	key, wrap := NewLockKey(), NewLockKey()
	wrapped := WrapLockKey(wrap, key, "one")
	if got, err := UnwrapLockKey(wrap, wrapped, "one"); err != nil || !bytes.Equal(got, key) {
		t.Fatalf("it opens as %x, %v", got, err)
	}
	if _, err := UnwrapLockKey(wrap, wrapped, "two"); err == nil {
		t.Error("the key of one lock passes for another's")
	}
	if _, err := UnwrapLockKey(NewLockKey(), wrapped, "one"); err == nil {
		t.Error("any key opens it")
	}
	recovery := NewRecoveryKey()
	public, err := LockRecoveryPublic(recovery)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := SealLockKey(public, key, "one")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := OpenLockKey(recovery, sealed, "one"); err != nil || !bytes.Equal(got, key) {
		t.Fatalf("the recovery key opens it as %x, %v", got, err)
	}
	if _, err := OpenLockKey(recovery, sealed, "two"); err == nil {
		t.Error("the recovery key takes the key of one lock for another's")
	}
	if _, err := OpenLockKey(NewRecoveryKey(), sealed, "one"); err == nil {
		t.Error("any recovery key opens it")
	}
	if _, err := OpenLockKey("nonsense", sealed, "one"); err == nil {
		t.Error("nonsense opens it")
	}
}

func TestLockBox(t *testing.T) {
	key := NewLockKey()
	one, two := NewLockBox(key, "one"), NewLockBox(key, "two")
	text, file, public := one.SealText("a", []byte("words")), one.SealFile("a", []byte("scan")), one.SealPublic([]byte("half"))
	if got, err := one.OpenText("a", text); err != nil || string(got) != "words" {
		t.Fatalf("text: %q, %v", got, err)
	}
	if got, err := one.OpenFile("a", file); err != nil || string(got) != "scan" {
		t.Fatalf("file: %q, %v", got, err)
	}
	if got, err := one.OpenPublic(public); err != nil || string(got) != "half" {
		t.Fatalf("public: %q, %v", got, err)
	}
	for what, err := range map[string]error{
		"another name":       second(one.OpenText("b", text)),
		"another lock":       second(two.OpenText("a", text)),
		"another file name":  second(one.OpenFile("b", file)),
		"a file as text":     second(one.OpenText("a", file)),
		"another lock's key": second(two.OpenPublic(public)),
		"damage":             second(one.OpenText("a", append(bytes.Clone(text[:len(text)-1]), text[len(text)-1]^1))),
	} {
		if err == nil {
			t.Errorf("%s passes", what)
		}
	}
	if len(one.SealText("a", []byte("a"))) != len(one.SealText("a", bytes.Repeat([]byte("a"), 200))) {
		t.Error("a short text shows its length")
	}
}

func second(_ []byte, err error) error { return err }
