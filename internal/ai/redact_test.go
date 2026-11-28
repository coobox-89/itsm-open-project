package ai

import (
	"strings"
	"testing"
)

func TestRedactAndRestore(t *testing.T) {
	in := "Sono Anna (anna.rossi@studiobianchi.it, tel. +39 02 1234 5678, cell 347 123 4567). " +
		"CF RSSNNA80A41F205X, IBAN IT60X0542811101000000123456, P.IVA 01234567890, IP 10.0.12.7. " +
		"Scrivete ad anna.rossi@studiobianchi.it."
	r := NewRedactor().Redact(in)

	for _, secret := range []string{"anna.rossi@", "1234 5678", "347 123 4567", "RSSNNA80A41F205X", "IT60X0542811101000000123456", "01234567890", "10.0.12.7"} {
		if strings.Contains(r.Text, secret) {
			t.Errorf("%q not redacted: %s", secret, r.Text)
		}
	}
	if strings.Count(r.Text, "[EMAIL_1]") != 2 {
		t.Errorf("the same email must map to the same placeholder: %s", r.Text)
	}
	if got := r.Restore(r.Text); got != in {
		t.Errorf("restore mismatch:\n got %s\nwant %s", got, in)
	}
}

func TestRedactLeavesTicketNumbersAlone(t *testing.T) {
	in := "Vedi INC-1042 e la priorità P2 del 24/12."
	if r := NewRedactor().Redact(in); r.Text != in || r.Count() != 0 {
		t.Fatalf("unexpected redaction: %s", r.Text)
	}
}
