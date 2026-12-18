package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"rsc.io/qr"
)

// Two-step sign-in with an authenticator app (TOTP, RFC 6238: 30 seconds,
// 6 digits, SHA-1), with recovery codes for a lost phone.

var (
	ErrBadCode       = errors.New("codice non valido o già usato")
	ErrNoTwoFactor   = errors.New("per la verifica in due passaggi serve ITSM_ENCRYPTION_KEY sul server")
	errTwoFactorOn   = ValidationError{"la verifica in due passaggi è già attiva"}
	errTwoFactorOff  = ValidationError{"la verifica in due passaggi non è attiva"}
	errSetupMissing  = ValidationError{"genera prima il codice da inquadrare con l'app"}
	b32              = base32.StdEncoding.WithPadding(base32.NoPadding)
	mfaAudience      = "alveo-mfa"
	mfaChallengeLife = 5 * time.Minute
)

const totpStep = 30

// totpAt is the code of a secret at a time step.
func totpAt(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", code%1_000_000)
}

// TOTP is the current code of a base32 secret (for tests and tools).
func TOTP(secret string, at time.Time) string {
	key, _ := b32.DecodeString(strings.ToUpper(secret))
	return totpAt(key, at.Unix()/totpStep)
}

// matchStep returns the time step the code belongs to, accepting one step
// of clock drift either way, or 0.
func matchStep(secret []byte, code string, now time.Time) int64 {
	cur := now.Unix() / totpStep
	for _, st := range []int64{cur, cur - 1, cur + 1} {
		if hmac.Equal([]byte(totpAt(secret, st)), []byte(code)) {
			return st
		}
	}
	return 0
}

func cleanCode(code string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}

func recoveryHash(code string) string {
	sum := sha256.Sum256([]byte("alveo-recovery:" + cleanCode(code)))
	return hex.EncodeToString(sum[:])
}

// TwoFactorSetup is what the person scans with the authenticator app.
type TwoFactorSetup struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
	// QR is the URI as a PNG image, in a data: URL.
	QR string `json:"qr"`
}

// SetupTwoFactor creates a new secret for the person, not yet active.
func (s *Service) SetupTwoFactor(ctx context.Context, p Principal) (TwoFactorSetup, error) {
	if s.Box == nil {
		return TwoFactorSetup{}, ErrNoTwoFactor
	}
	if p.UserID == "" {
		return TwoFactorSetup{}, ErrUnauthorized
	}
	var on bool
	if err := s.Pool.QueryRow(ctx, `SELECT totp_enabled_at IS NOT NULL FROM users WHERE id = $1`, p.UserID).Scan(&on); err != nil {
		return TwoFactorSetup{}, err
	}
	if on {
		return TwoFactorSetup{}, errTwoFactorOn
	}
	raw := make([]byte, 20)
	_, _ = rand.Read(raw)
	secret := b32.EncodeToString(raw)
	sealed, err := s.Box.Seal(secret, "totp:"+p.UserID)
	if err != nil {
		return TwoFactorSetup{}, err
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE users SET totp_secret = $2 WHERE id = $1`, p.UserID, sealed); err != nil {
		return TwoFactorSetup{}, err
	}
	uri := fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=%s&period=30&digits=6",
		url.PathEscape("Alveo:"+p.Email), secret, url.QueryEscape("Alveo"))
	out := TwoFactorSetup{Secret: secret, URI: uri}
	if c, err := qr.Encode(uri, qr.M); err == nil {
		c.Scale = 6
		out.QR = "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG())
	}
	return out, nil
}

// secretOf opens the TOTP secret of a user.
func (s *Service) secretOf(ctx context.Context, tx pgx.Tx, userID string) (key []byte, enabled bool, last int64, codes []string, err error) {
	var sealed *string
	var enabledAt *time.Time
	err = tx.QueryRow(ctx, `SELECT totp_secret, totp_enabled_at, totp_last_step, recovery_codes FROM users WHERE id = $1 FOR UPDATE`, userID).
		Scan(&sealed, &enabledAt, &last, &codes)
	if err != nil || sealed == nil {
		return nil, enabledAt != nil, last, codes, err
	}
	if s.Box == nil {
		return nil, enabledAt != nil, last, codes, ErrNoTwoFactor
	}
	plain, err := s.Box.Open(*sealed, "totp:"+userID)
	if err != nil {
		return nil, enabledAt != nil, last, codes, err
	}
	key, err = b32.DecodeString(plain)
	return key, enabledAt != nil, last, codes, err
}

// checkCode accepts a fresh authenticator code or an unused recovery code,
// and consumes it.
func (s *Service) checkCode(ctx context.Context, tx pgx.Tx, userID, code string, allowRecovery bool) error {
	key, _, last, codes, err := s.secretOf(ctx, tx, userID)
	if err != nil {
		return err
	}
	code = cleanCode(code)
	if key != nil && len(code) == 6 {
		if st := matchStep(key, code, s.now()); st != 0 && st > last {
			_, err := tx.Exec(ctx, `UPDATE users SET totp_last_step = $2 WHERE id = $1`, userID, st)
			return err
		}
		return ErrBadCode
	}
	if allowRecovery && code != "" {
		h := recoveryHash(code)
		for i, c := range codes {
			if hmac.Equal([]byte(c), []byte(h)) {
				rest := append(append([]string{}, codes[:i]...), codes[i+1:]...)
				_, err := tx.Exec(ctx, `UPDATE users SET recovery_codes = $2 WHERE id = $1`, userID, rest)
				return err
			}
		}
	}
	return ErrBadCode
}

// EnableTwoFactor turns the verification on once the person proves the
// app works, and returns the recovery codes, shown once.
func (s *Service) EnableTwoFactor(ctx context.Context, p Principal, code string) ([]string, error) {
	if p.UserID == "" {
		return nil, ErrUnauthorized
	}
	codes := make([]string, 8)
	hashes := make([]string, 8)
	for i := range codes {
		b := make([]byte, 5)
		_, _ = rand.Read(b)
		c := strings.ToLower(b32.EncodeToString(b))
		codes[i] = c[:4] + "-" + c[4:]
		hashes[i] = recoveryHash(codes[i])
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		key, enabled, _, _, err := s.secretOf(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if enabled {
			return errTwoFactorOn
		}
		if key == nil {
			return errSetupMissing
		}
		if err := s.checkCode(ctx, tx, p.UserID, code, false); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE users SET totp_enabled_at = now(), recovery_codes = $2 WHERE id = $1`, p.UserID, hashes)
		return err
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// DisableTwoFactor turns the verification off, with a current code or a
// recovery code.
func (s *Service) DisableTwoFactor(ctx context.Context, p Principal, code string) error {
	if p.UserID == "" {
		return ErrUnauthorized
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		_, enabled, _, _, err := s.secretOf(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if !enabled {
			return errTwoFactorOff
		}
		if err := s.checkCode(ctx, tx, p.UserID, code, true); err != nil {
			return err
		}
		return clearTwoFactor(ctx, tx, p.UserID)
	})
}

func clearTwoFactor(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `UPDATE users SET totp_secret = NULL, totp_enabled_at = NULL, recovery_codes = '{}', totp_last_step = 0 WHERE id = $1`, userID)
	return err
}

// ResetTwoFactor turns off the verification of a member of the workspace
// who lost the phone and the recovery codes. It reports whether it was on.
func (s *Service) ResetTwoFactor(ctx context.Context, tenantID, email string) (bool, error) {
	var was bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var userID string
		err := tx.QueryRow(ctx, `SELECT u.id, u.totp_enabled_at IS NOT NULL FROM users u JOIN memberships m ON m.user_id = u.id AND m.tenant_id = $1
			WHERE u.email = $2`, tenantID, normEmail(email)).Scan(&userID, &was)
		if errors.Is(err, pgx.ErrNoRows) {
			return ValidationError{"questa persona non ha un accesso a questo spazio di lavoro"}
		}
		if err != nil {
			return err
		}
		if err := clearTwoFactor(ctx, tx, userID); err != nil {
			return err
		}
		// Open sessions end: the person signs in again with the password.
		_, err = tx.Exec(ctx, `UPDATE users SET tokens_valid_after = now() WHERE id = $1`, userID)
		return err
	})
	return was, err
}

// twoFactorOn reports whether the user signs in with a second step.
func (s *Service) twoFactorOn(ctx context.Context, userID string) (bool, error) {
	var on bool
	err := s.Pool.QueryRow(ctx, `SELECT totp_enabled_at IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&on)
	return on, err
}

// challenge is the answer to a correct password when a code is needed.
func (s *Service) challenge(userID string) (Session, error) {
	now := s.now()
	tok, err := sign(s.Key, claims{Sub: userID, Tid: "-", Aud: mfaAudience, Iat: now.Unix(), Ims: now.UnixMilli(), Exp: now.Add(mfaChallengeLife).Unix()})
	if err != nil {
		return Session{}, err
	}
	return Session{MFARequired: true, MFAToken: tok}, nil
}

// LoginTwoFactor completes the sign-in with the code of the app or a
// recovery code.
func (s *Service) LoginTwoFactor(ctx context.Context, token, code string) (Session, error) {
	c, err := verifyAud(s.Key, token, s.now(), mfaAudience)
	if err != nil {
		return Session{}, ValidationError{"la richiesta di accesso è scaduta: inserisci di nuovo email e password"}
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return s.checkCode(ctx, tx, c.Sub, code, true)
	})
	if err != nil {
		return Session{}, err
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, c.Sub); err != nil {
		return Session{}, err
	}
	return s.issue(ctx, c.Sub, "")
}

// RecoveryCodesLeft counts the unused recovery codes of the person.
func (s *Service) RecoveryCodesLeft(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT coalesce(array_length(recovery_codes, 1), 0) FROM users WHERE id = $1`, userID).Scan(&n)
	return n, err
}
