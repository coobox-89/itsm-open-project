package secret

import (
	"errors"
	"strings"
	"testing"
)

func TestSealOpen(t *testing.T) {
	b, err := New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := b.Seal("sk-test-1234567890", "tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tok, "sk-test") {
		t.Fatal("ciphertext contains the plain value")
	}
	got, err := b.Open(tok, "tenant-a")
	if err != nil || got != "sk-test-1234567890" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := b.Open(tok, "tenant-b"); !errors.Is(err, ErrUndecryptable) {
		t.Fatalf("other scope opened the value: %v", err)
	}
	other, _ := New(strings.Repeat("x", 32))
	if _, err := other.Open(tok, "tenant-a"); !errors.Is(err, ErrUndecryptable) {
		t.Fatalf("other key opened the value: %v", err)
	}
}

func TestShortKeyAndHint(t *testing.T) {
	if _, err := New("short"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("short key accepted: %v", err)
	}
	var nb *Box
	if _, err := nb.Seal("x", "y"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("nil box sealed")
	}
	if Hint("sk-abcdefgh1234") != "…1234" || Hint("short") != "…" {
		t.Fatal("hint")
	}
}
