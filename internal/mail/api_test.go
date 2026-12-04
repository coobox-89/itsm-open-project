package mail

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPISend(t *testing.T) {
	for _, tc := range []struct{ provider, header, want string }{
		{"brevo", "api-key", "k1"},
		{"resend", "Authorization", "Bearer k1"},
	} {
		var got map[string]any
		var auth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth = r.Header.Get(tc.header)
			_ = json.NewDecoder(r.Body).Decode(&got)
			w.WriteHeader(http.StatusCreated)
		}))
		a := &API{Provider: tc.provider, Key: "k1", From: "Alveo <noreply@example.com>", Endpoint: srv.URL}
		if err := a.Send("anna@example.com", "Ciao è", "testo"); err != nil {
			t.Fatalf("%s: %v", tc.provider, err)
		}
		srv.Close()
		if auth != tc.want {
			t.Errorf("%s: auth %q", tc.provider, auth)
		}
		if got["subject"] != "Ciao è" {
			t.Errorf("%s: payload %v", tc.provider, got)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"sender not verified"}`, http.StatusBadRequest)
	}))
	defer srv.Close()
	a := &API{Provider: "brevo", Key: "k", From: "noreply@example.com", Endpoint: srv.URL}
	if err := a.Send("x@example.com", "s", "b"); err == nil {
		t.Fatal("expected an error from a 400")
	}
	if err := a.Send("x@example.com\r\nBcc: y", "s", "b"); err == nil {
		t.Fatal("expected header injection to be refused")
	}
}
