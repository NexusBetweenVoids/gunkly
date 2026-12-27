package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/api"
	"github.com/NexusBetweenVoids/gunkly/internal/auth"
	"github.com/NexusBetweenVoids/gunkly/internal/db"
	"github.com/NexusBetweenVoids/gunkly/internal/mail"
	"github.com/NexusBetweenVoids/gunkly/internal/notify"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
	"github.com/NexusBetweenVoids/gunkly/internal/webhook"
)

func splitHostPort(addr string) (string, string, error) {
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		return "", "", fmt.Errorf("listen address %q: %w", addr, err)
	}
	return h, p, nil
}

// backup writes a consistent SQLite snapshot: "-" streams to stdout, a path
// is written as given (must not exist), and no argument writes
// <data dir>/backups/gunkly-<timestamp>.db.
func (a *app) backup(ctx context.Context, dst string, stdout io.Writer) error {
	if a.db.Dialect != db.SQLite {
		return errors.New("backup supports SQLite only; use pg_dump for Postgres")
	}
	if dst == "-" {
		return a.db.Backup(ctx, stdout)
	}
	if dst == "" {
		dir := filepath.Join(filepath.Dir(a.sqlitePath), "backups")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		dst = filepath.Join(dir, "gunkly-"+time.Now().UTC().Format("20060102T150405Z")+".db")
	}
	if err := a.db.BackupFile(ctx, dst); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, dst)
	return err
}

// allowPasswordLogin is the way back in when single sign-on is the only way to
// sign in and the provider is broken. It takes effect at once, also in a
// running server.
func (a *app) allowPasswordLogin(ctx context.Context, stdout io.Writer) error {
	if err := a.requireCurrent(ctx); err != nil {
		return err
	}
	srv := api.New(api.Options{Store: a.store, Limits: a.limits, Keyring: a.keyring, BaseURL: a.cfg.BaseURL, Env: a.cfg.Overrides,
		SMTP: a.smtp(), SSO: a.ssoConfig(), HostedMode: a.cfg.HostedMode, Logger: a.log, Version: version})
	changed, err := srv.AllowPasswordLogin(ctx)
	if err != nil {
		return err
	}
	msg := "Password and passkey sign-in are allowed again. No restart needed.\n" +
		"If an administrator has no password: gunkly admin reset-password <user>\n"
	if !changed {
		msg = "Password and passkey sign-in were already allowed; nothing changed.\n"
	}
	_, err = fmt.Fprint(stdout, msg)
	return err
}

// adminCommand implements `gunkly admin reset-password|reset-2fa <user>`.
func (a *app) adminCommand(ctx context.Context, sub, login string, stdout io.Writer) error {
	if err := a.requireCurrent(ctx); err != nil {
		return err
	}
	u, err := a.store.UserByLogin(ctx, login)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no user %q", login)
	} else if err != nil {
		return err
	}
	via := map[string]string{"user": u.ID, "via": "cli"}
	switch sub {
	case "reset-password":
		pw := api.NewRandomPassword()
		if err := a.store.SetPassword(ctx, u.ID, auth.HashPassword(pw), ""); err != nil {
			return err
		}
		// Recorded against the account so the owner sees it in their own audit log.
		if err := a.store.Audit(ctx, store.AuditEvent{ActorUserID: u.ID, Event: store.AuditPasswordReset, Meta: via}); err != nil {
			return err
		}
		// Printed once to the operator's terminal; never logged.
		if _, err = fmt.Fprintf(stdout, "New password for %s: %s\nAll of their sessions were signed out.\n", u.Username, pw); err != nil {
			return err
		}
		if st, serr := a.store.InstanceSettings(ctx); serr == nil && st.SSOOnlyIssuer != "" {
			_, err = fmt.Fprintln(stdout, "Single sign-on is set as the only way to sign in. To use this password, first run: gunkly admin allow-password-login")
		}
		return err
	case "reset-2fa":
		if err := a.store.DisableTwoFactor(ctx, u.ID, ""); err != nil {
			return err
		}
		if err := a.store.Audit(ctx, store.AuditEvent{ActorUserID: u.ID, Event: store.AuditTOTPDisable, Meta: via}); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "Two-factor authentication (authenticator app, email codes, passkeys, recovery codes) removed for %s.\n", u.Username)
		return err
	}
	return fmt.Errorf("unknown admin command %q", sub)
}

// rotator re-encrypts one kind of stored ciphertext with the current key.
type rotator struct {
	name string
	run  func(ctx context.Context, s *store.Store, k *auth.Keyring) (int, error)
}

// rotators lists every encrypted column `gunkly rotate-key` must rewrite.
// Add an entry for each new ciphertext column (notification URLs, VAPID
// keys, ...); each must use the same associated data as its writer.
var rotators = []rotator{
	{name: "totp secrets", run: func(ctx context.Context, s *store.Store, k *auth.Keyring) (int, error) {
		return s.RotateTOTPSecrets(ctx, func(userID, ct string) (string, error) {
			return reencrypt(k, ct, []byte("totp:"+userID))
		})
	}},
	{name: "notification channel URLs", run: notify.RotateSecrets},
	{name: "web push keys", run: notify.RotatePushSecrets},
	{name: "webhook URLs and signing secrets", run: webhook.RotateSecrets},
	{name: "admin configuration secrets", run: func(ctx context.Context, s *store.Store, k *auth.Keyring) (int, error) {
		return s.RotateConfigSecrets(ctx, api.SecretConfigKeys(), func(key, ct string) (string, error) {
			return reencrypt(k, ct, api.ConfigAD(key))
		})
	}},
	{name: "queued emails", run: rotateOutbox},
}

// rotateOutbox re-encrypts the sealed payload of every queued email. One sent
// or given up meanwhile is skipped.
func rotateOutbox(ctx context.Context, s *store.Store, k *auth.Keyring) (int, error) {
	n, after := 0, ""
	for {
		page, err := s.OutboxSecrets(ctx, after, 500)
		if err != nil || len(page) == 0 {
			return n, err
		}
		for _, m := range page {
			after = m.ID
			if !k.NeedsRotation(m.Ciphertext) {
				continue
			}
			ct, err := reencrypt(k, m.Ciphertext, mail.SealAD(m.ID))
			if err != nil {
				return n, fmt.Errorf("queued email %s: %w", m.ID, err)
			}
			switch err := s.ReplaceOutboxPayload(ctx, m.ID, m.Ciphertext, ct); {
			case err == nil:
				n++
			case errors.Is(err, store.ErrConflict), errors.Is(err, store.ErrNotFound):
			default:
				return n, err
			}
		}
	}
}

// reencrypt returns ct unchanged if it already uses the current key.
func reencrypt(k *auth.Keyring, ct string, ad []byte) (string, error) {
	if !k.NeedsRotation(ct) {
		return ct, nil
	}
	pt, err := k.Decrypt(ct, ad)
	if err != nil {
		return "", err
	}
	return k.Encrypt(pt, ad), nil
}

func (a *app) rotateKey(ctx context.Context, stdout io.Writer) error {
	if err := a.requireCurrent(ctx); err != nil {
		return err
	}
	for _, r := range rotators {
		n, err := r.run(ctx, a.store, a.keyring)
		if err != nil {
			return fmt.Errorf("rotate %s: %w", r.name, err)
		}
		if _, err := fmt.Fprintf(stdout, "%s: %d re-encrypted\n", r.name, n); err != nil {
			return err
		}
	}
	return nil
}
