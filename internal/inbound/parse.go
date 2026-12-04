package inbound

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/mail"
	"regexp"
	"strings"
	"time"

	_ "github.com/emersion/go-message/charset" // decodes the charsets of Italian mail (ISO-8859-1, Windows-1252)
	gomail "github.com/emersion/go-message/mail"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Message is an email reduced to what a ticket needs.
type Message struct {
	MessageID string
	FromName  string
	From      string
	To        []string
	Subject   string
	// Text is the body as plain text (HTML converted).
	Text  string
	Date  time.Time
	Files []ticket.File
	// Auto marks automatic messages (out of office, delivery reports,
	// bulk mail): they never open tickets, so two systems cannot answer
	// each other forever.
	Auto bool
}

// MaxMessage is the largest email read; bigger ones are skipped.
const MaxMessage = 40 << 20

// Parse reads a raw RFC 5322 message.
func Parse(raw []byte) (Message, error) {
	if len(raw) > MaxMessage {
		return Message{}, fmt.Errorf("messaggio troppo grande (%d MB)", len(raw)>>20)
	}
	r, err := gomail.CreateReader(bytes.NewReader(raw))
	if err != nil && r == nil {
		return Message{}, err
	}
	h := r.Header
	var m Message
	m.MessageID, _ = h.MessageID()
	if m.MessageID == "" {
		// Without a Message-ID the content identifies the message.
		m.MessageID = fmt.Sprintf("sha-%x", hashOf(raw))
	}
	if from, err := h.AddressList("From"); err == nil && len(from) > 0 {
		m.From, m.FromName = strings.ToLower(strings.TrimSpace(from[0].Address)), strings.TrimSpace(from[0].Name)
	}
	if rt, err := h.AddressList("Reply-To"); err == nil && len(rt) > 0 && m.From == "" {
		m.From = strings.ToLower(rt[0].Address)
	}
	for _, k := range []string{"To", "Cc"} {
		if list, err := h.AddressList(k); err == nil {
			for _, a := range list {
				m.To = append(m.To, strings.ToLower(a.Address))
			}
		}
	}
	m.Subject, _ = h.Subject()
	m.Subject = strings.TrimSpace(m.Subject)
	m.Date, _ = h.Date()
	m.Auto = isAuto(h.Header.Get)

	var plain, htmlBody string
	for {
		p, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// A broken part ends the reading: what was read is kept.
			break
		}
		switch ph := p.Header.(type) {
		case *gomail.InlineHeader:
			ct, params, _ := ph.ContentType()
			body, _ := io.ReadAll(io.LimitReader(p.Body, MaxMessage))
			switch {
			case ct == "text/plain" && plain == "":
				plain = string(body)
			case ct == "text/html" && htmlBody == "":
				htmlBody = string(body)
			case strings.HasPrefix(ct, "image/"):
				// Images shown in the text (signatures, screenshots).
				name := params["name"]
				if name == "" {
					name = "immagine" + extFor(ct)
				}
				m.Files = append(m.Files, ticket.File{Name: name, ContentType: ct, Data: body, Inline: true})
			}
		case *gomail.AttachmentHeader:
			name, _ := ph.Filename()
			ct, _, _ := ph.ContentType()
			body, _ := io.ReadAll(io.LimitReader(p.Body, ticket.MaxAttachment+1))
			if name == "" {
				name = "allegato" + extFor(ct)
			}
			m.Files = append(m.Files, ticket.File{Name: name, ContentType: ct, Data: body})
		}
	}
	m.Text = strings.TrimSpace(plain)
	if m.Text == "" && htmlBody != "" {
		m.Text = HTMLToText(htmlBody)
	}
	m.Text = normalizeNewlines(m.Text)
	if m.Subject == "" {
		m.Subject = "(senza oggetto)"
	}
	return m, nil
}

func hashOf(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:12]
}

func extFor(ct string) string {
	if exts, _ := mime.ExtensionsByType(ct); len(exts) > 0 {
		return exts[0]
	}
	return ""
}

// isAuto recognises out-of-office replies, delivery reports and bulk mail
// (RFC 3834 and the usual headers of mail servers).
func isAuto(get func(string) string) bool {
	if v := strings.ToLower(get("Auto-Submitted")); v != "" && v != "no" {
		return true
	}
	switch strings.ToLower(get("Precedence")) {
	case "bulk", "junk", "list", "auto_reply":
		return true
	}
	for _, k := range []string{"X-Autoreply", "X-Autorespond", "X-Auto-Response-Suppress"} {
		if v := strings.ToLower(get(k)); v != "" && (k != "X-Auto-Response-Suppress" || strings.Contains(v, "all") || strings.Contains(v, "autoreply")) {
			return true
		}
	}
	return strings.HasPrefix(strings.ToLower(get("Content-Type")), "multipart/report")
}

var (
	reBlock   = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/li|/tr|/h[1-6])[^>]*>`)
	reLi      = regexp.MustCompile(`(?i)<\s*li[^>]*>`)
	reDrop    = regexp.MustCompile(`(?is)<\s*(style|script|head)[^>]*>.*?<\s*/\s*(style|script|head)\s*>`)
	reTag     = regexp.MustCompile(`(?s)<[^>]*>`)
	reSpaces  = regexp.MustCompile(`[ \t\x{00a0}]+`)
	reNewline = regexp.MustCompile(`\n{3,}`)
)

// HTMLToText turns an HTML body into readable text.
func HTMLToText(s string) string {
	s = reDrop.ReplaceAllString(s, "")
	s = reBlock.ReplaceAllString(s, "\n")
	s = reLi.ReplaceAllString(s, "\n• ")
	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(reNewline.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.TrimSpace(reNewline.ReplaceAllString(s, "\n\n"))
}

var quoteStart = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^\s*(il|in data)\s.{0,120}\s(ha scritto|scrisse)\s*:\s*$`),
	regexp.MustCompile(`(?i)^\s*on\s.{0,120}\swrote\s*:\s*$`),
	regexp.MustCompile(`(?i)^\s*-{2,}\s*(messaggio originale|original message|messaggio inoltrato|forwarded message)\s*-{2,}`),
	regexp.MustCompile(`^\s*_{20,}\s*$`),
	regexp.MustCompile(`(?i)^\s*(da|from)\s*:\s.+@`),
}

// StripQuote keeps the new part of a reply: the quoted message below it
// (the "Il giorno ... ha scritto:" block or the > lines) is dropped.
func StripQuote(s string) string {
	lines := strings.Split(s, "\n")
	out := []string{}
	for _, l := range lines {
		cut := false
		for _, re := range quoteStart {
			if re.MatchString(l) {
				cut = true
				break
			}
		}
		if cut {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(l), ">") {
			continue
		}
		out = append(out, l)
	}
	text := strings.TrimSpace(strings.Join(out, "\n"))
	if text == "" {
		return strings.TrimSpace(s)
	}
	return text
}

// cleanSubject drops the Re:/R:/Fwd:/I: prefixes of replies and forwards.
func cleanSubject(s string) string {
	re := regexp.MustCompile(`(?i)^\s*((re|r|fw|fwd|i|inoltra|aw|wg|sv)\s*(\[\d+\])?\s*:\s*)+`)
	return strings.TrimSpace(re.ReplaceAllString(s, ""))
}

// parseAddress accepts "Name <a@b>" or a bare address.
func parseAddress(s string) (string, error) {
	a, err := mail.ParseAddress(strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	return strings.ToLower(a.Address), nil
}
