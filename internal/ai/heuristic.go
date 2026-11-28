package ai

import (
	"strings"
	"unicode"
)

// Heuristic is the "no AI" fallback: deterministic keyword rules that give a
// usable suggestion with no model and no data leaving the installation.
func Heuristic(in TicketInput) Suggestion {
	text := strings.ToLower(in.Title + " " + in.Description)

	category, why := "Altro", "nessuna parola chiave riconosciuta"
	rules := []struct {
		category string
		words    []string
	}{
		{"Rete e VPN", []string{"vpn", "rete", "wifi", "wi-fi", "connession", "internet", "firewall"}},
		{"Email e collaborazione", []string{"email", "e-mail", "posta", "outlook", "teams", "calendario"}},
		{"Stampanti", []string{"stampant", "toner", "scanner"}},
		{"Accessi e account", []string{"password", "accesso", "account", "login", "bloccat", "mfa"}},
		{"Postazioni di lavoro", []string{"pc", "portatile", "laptop", "monitor", "mouse", "tastiera", "notebook"}},
		{"Applicazioni", []string{"gestionale", "erp", "crm", "applicazione", "software", "programma"}},
	}
	for _, r := range rules {
		if w, ok := firstMatch(text, r.words); ok {
			category, why = r.category, "parola chiave \""+w+"\""
			break
		}
	}

	priority := 3
	switch {
	case containsAny(text, "tutti", "colleghi", "intera sede", "tutto l'ufficio", "bloccati", "fermo", "down", "non funziona niente"):
		priority = 2
		why += "; impatto su più persone"
	case containsAny(text, "urgente") && !containsAny(text, "non urgente"):
		priority = 2
		why += "; segnalato come urgente"
	case containsAny(text, "quando potete", "non urgente", "richiesta", "vorrei"):
		priority = 4
		why += "; richiesta non urgente"
	}
	if containsAny(text, "produzione ferma", "data breach", "ransomware", "violazione") {
		priority = 1
		why += "; possibile incidente critico"
	}

	sentiment := 0.0
	if containsAny(text, "urgente", "ancora", "di nuovo", "inaccettabile", "!!!") {
		sentiment = -0.5
	}
	if containsAny(text, "grazie", "cortesemente", "per favore") {
		sentiment += 0.3
	}

	return Suggestion{
		Summary:   summarize(in),
		Category:  category,
		Priority:  priority,
		Draft:     "Buongiorno,\nabbiamo preso in carico la sua segnalazione \"" + strings.TrimSpace(in.Title) + "\" e la aggiorneremo appena avremo novità.\nIl service desk",
		Why:       "Regole locali senza AI: " + why + ".",
		Sentiment: sentiment,
	}
}

func summarize(in TicketInput) string {
	d := strings.TrimSpace(in.Description)
	if d == "" {
		return strings.TrimSpace(in.Title)
	}
	if i := strings.IndexAny(d, ".!?\n"); i > 0 && i < 220 {
		d = d[:i+1]
	} else if len([]rune(d)) > 220 {
		d = string([]rune(d)[:217]) + "..."
	}
	return strings.TrimRightFunc(d, unicode.IsSpace)
}

func firstMatch(text string, words []string) (string, bool) {
	for _, w := range words {
		if containsWord(text, w) {
			return w, true
		}
	}
	return "", false
}

// containsWord matches w at the start of a word, so "pc" does not match "spcs".
func containsWord(text, w string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], w)
		if j < 0 {
			return false
		}
		pos := i + j
		if pos == 0 || !isLetter(text[pos-1]) {
			return true
		}
		i = pos + 1
	}
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' }

func containsAny(text string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}
