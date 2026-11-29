// Package mail sends plain-text email through an SMTP server.
package mail

import (
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// Sender delivers one message. A nil *SMTP means no server is configured.
type Sender interface {
	Send(to, subject, body string) error
}

// SMTP is a server reached with STARTTLS (when offered) and optional login.
type SMTP struct {
	Host, Port, User, Password, From string
}

// FromEnv reads ITSM_SMTP_HOST, ITSM_SMTP_PORT (default 587),
// ITSM_SMTP_USER, ITSM_SMTP_PASSWORD and ITSM_SMTP_FROM. It returns nil when
// no host is set.
func FromEnv() *SMTP {
	host := strings.TrimSpace(os.Getenv("ITSM_SMTP_HOST"))
	if host == "" {
		return nil
	}
	s := &SMTP{Host: host, Port: os.Getenv("ITSM_SMTP_PORT"), User: os.Getenv("ITSM_SMTP_USER"),
		Password: os.Getenv("ITSM_SMTP_PASSWORD"), From: os.Getenv("ITSM_SMTP_FROM")}
	if s.Port == "" {
		s.Port = "587"
	}
	if s.From == "" {
		s.From = s.User
	}
	return s
}

// Send delivers the message.
func (s *SMTP) Send(to, subject, body string) error {
	if s == nil {
		return errors.New("nessun server SMTP configurato")
	}
	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") {
		return errors.New("indirizzo o oggetto non validi")
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n",
		s.From, to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z), strings.ReplaceAll(body, "\n", "\r\n"))
	var auth smtp.Auth
	if s.User != "" {
		auth = smtp.PlainAuth("", s.User, s.Password, s.Host)
	}
	return smtp.SendMail(net.JoinHostPort(s.Host, s.Port), auth, s.From, []string{to}, []byte(msg))
}
