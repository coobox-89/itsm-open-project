package inbound

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// Raw is a message as the mailbox gave it, with what is needed to mark it
// read once imported.
type Raw struct {
	Ref  string
	Data []byte
}

// Fetcher reads the unread messages of a mailbox and marks them read.
type Fetcher interface {
	Fetch(ctx context.Context, max int) ([]Raw, error)
	MarkRead(ctx context.Context, ref string) error
	Close() error
}

// Connect opens the mailbox.
func Connect(ctx context.Context, mb Mailbox, secret string, allowPrivate bool) (Fetcher, error) {
	switch mb.Kind {
	case "imap":
		return dialIMAP(ctx, mb, secret, allowPrivate)
	case "microsoft":
		return newGraph(ctx, mb, secret)
	}
	return nil, fmt.Errorf("tipo di casella sconosciuto %q", mb.Kind)
}

func publicIP(ip net.IP) bool {
	return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast())
}

func dialer(allowPrivate bool) *net.Dialer {
	d := &net.Dialer{Timeout: 15 * time.Second}
	if !allowPrivate {
		// Mail servers set from the console must be public: the check runs
		// at connection time, so a DNS change cannot reach the internal network.
		d.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || !publicIP(ip) {
				return errors.New("il server di posta deve avere un indirizzo pubblico")
			}
			return nil
		}
	}
	return d
}

type imapFetcher struct {
	c    *imapclient.Client
	seen map[string]imap.UID
}

func dialIMAP(ctx context.Context, mb Mailbox, password string, allowPrivate bool) (*imapFetcher, error) {
	if mb.Host == "" || mb.Username == "" {
		return nil, errors.New("indica server e utente della casella")
	}
	addr := net.JoinHostPort(mb.Host, strconv.Itoa(mb.Port))
	conn, err := dialer(allowPrivate).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("connessione a %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	opts := &imapclient.Options{TLSConfig: &tls.Config{ServerName: mb.Host, MinVersion: tls.VersionTLS12}}
	var c *imapclient.Client
	switch {
	case mb.TLS && mb.Port == 993:
		c = imapclient.New(tls.Client(conn, opts.TLSConfig), opts)
	case mb.TLS:
		if c, err = imapclient.NewStartTLS(conn, opts); err != nil {
			conn.Close()
			return nil, fmt.Errorf("STARTTLS: %w", err)
		}
	default:
		c = imapclient.New(conn, opts)
	}
	if err := c.WaitGreeting(); err != nil {
		c.Close()
		return nil, fmt.Errorf("il server non risponde come IMAP: %w", err)
	}
	if err := c.Login(mb.Username, password).Wait(); err != nil {
		c.Close()
		return nil, fmt.Errorf("accesso rifiutato: %w", err)
	}
	folder := mb.Folder
	if folder == "" {
		folder = "INBOX"
	}
	if _, err := c.Select(folder, nil).Wait(); err != nil {
		c.Close()
		return nil, fmt.Errorf("cartella %q: %w", folder, err)
	}
	return &imapFetcher{c: c, seen: map[string]imap.UID{}}, nil
}

func (f *imapFetcher) Fetch(_ context.Context, max int) ([]Raw, error) {
	data, err := f.c.UIDSearch(&imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagSeen, imap.FlagDeleted}}, nil).Wait()
	if err != nil {
		return nil, err
	}
	uids := data.AllUIDs()
	if len(uids) > max {
		uids = uids[:max]
	}
	if len(uids) == 0 {
		return nil, nil
	}
	section := &imap.FetchItemBodySection{Peek: true}
	msgs, err := f.c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
	if err != nil {
		return nil, err
	}
	out := []Raw{}
	for _, m := range msgs {
		ref := strconv.FormatUint(uint64(m.UID), 10)
		f.seen[ref] = m.UID
		out = append(out, Raw{Ref: ref, Data: m.FindBodySection(section)})
	}
	return out, nil
}

func (f *imapFetcher) MarkRead(_ context.Context, ref string) error {
	uid, ok := f.seen[ref]
	if !ok {
		return nil
	}
	return f.c.Store(imap.UIDSetNum(uid), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}, Silent: true}, nil).Close()
}

func (f *imapFetcher) Close() error {
	_ = f.c.Logout().Wait()
	return f.c.Close()
}

// graph reads a Microsoft 365 mailbox through Microsoft Graph with an app
// registered in Entra ID (application permission Mail.ReadWrite).
type graph struct {
	hc      *http.Client
	token   string
	mailbox string
	folder  string
	base    string
}

// GraphBase and GraphLogin are the Microsoft endpoints (tests replace them).
var (
	GraphBase  = "https://graph.microsoft.com/v1.0"
	GraphLogin = "https://login.microsoftonline.com"
)

func newGraph(ctx context.Context, mb Mailbox, secret string) (*graph, error) {
	if mb.MSTenant == "" || mb.MSClientID == "" || secret == "" || mb.Username == "" {
		return nil, errors.New("indica tenant, ID applicazione, segreto e indirizzo della casella")
	}
	hc := &http.Client{Timeout: 60 * time.Second}
	form := url.Values{"client_id": {mb.MSClientID}, "client_secret": {secret}, "grant_type": {"client_credentials"},
		"scope": {"https://graph.microsoft.com/.default"}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, GraphLogin+"/"+url.PathEscape(mb.MSTenant)+"/oauth2/v2.0/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("accesso a Microsoft: %w", err)
	}
	defer res.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&tok)
	if res.StatusCode != http.StatusOK || tok.AccessToken == "" {
		msg := tok.Error
		if d := strings.SplitN(tok.Description, "\r\n", 2)[0]; d != "" {
			msg = d
		}
		return nil, fmt.Errorf("Microsoft ha rifiutato l'accesso: %s", msg)
	}
	folder := mb.Folder
	if folder == "" || strings.EqualFold(folder, "INBOX") {
		folder = "inbox"
	}
	return &graph{hc: hc, token: tok.AccessToken, mailbox: mb.Username, folder: folder, base: GraphBase}, nil
}

func (g *graph) do(ctx context.Context, method, path string, body io.Reader, out any) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, g.base+"/users/"+url.PathEscape(g.mailbox)+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := g.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, MaxMessage+1))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		var e struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return nil, fmt.Errorf("Microsoft Graph %d: %s", res.StatusCode, strings.TrimSpace(e.Error.Code+" "+e.Error.Message))
	}
	if out != nil {
		return data, json.Unmarshal(data, out)
	}
	return data, nil
}

func (g *graph) Fetch(ctx context.Context, max int) ([]Raw, error) {
	var list struct {
		Value []struct {
			ID string `json:"id"`
		} `json:"value"`
	}
	q := url.Values{"$filter": {"isRead eq false"}, "$select": {"id"}, "$top": {strconv.Itoa(max)}}
	if _, err := g.do(ctx, http.MethodGet, "/mailFolders/"+url.PathEscape(g.folder)+"/messages?"+q.Encode(), nil, &list); err != nil {
		return nil, err
	}
	out := []Raw{}
	for _, m := range list.Value {
		data, err := g.do(ctx, http.MethodGet, "/messages/"+url.PathEscape(m.ID)+"/$value", nil, nil)
		if err != nil {
			return out, err
		}
		out = append(out, Raw{Ref: m.ID, Data: data})
	}
	return out, nil
}

func (g *graph) MarkRead(ctx context.Context, ref string) error {
	_, err := g.do(ctx, http.MethodPatch, "/messages/"+url.PathEscape(ref), strings.NewReader(`{"isRead":true}`), nil)
	return err
}

func (g *graph) Close() error { return nil }
