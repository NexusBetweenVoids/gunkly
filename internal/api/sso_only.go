package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image/png"
	"net/http"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// Single sign-on as the only way to sign in, and how its button looks (ADR
// 0020). While SSO-only is on, every route with the localLogin policy (password
// and passkey sign-in, password reset, sign-up, registration with an invite)
// answers 403 sso_only. Sessions, API tokens and step-up keep working.
//
// The way back when the provider is broken needs access to the server:
// `gunkly admin allow-password-login`, or GUNKLY_SSO_ONLY=false. It never
// switches off by itself because the provider cannot be reached: taking the
// provider down must not be a way to bring passwords back.

const (
	// ssoProofWindow is how recently the admin must have come back from the
	// provider to switch SSO-only on: proof that it works, and for them.
	ssoProofWindow = 10 * time.Minute

	ssoUnlinkedShown = 50
	ssoLogoMaxBytes  = 64 << 10
	ssoLogoMaxSide   = 512
)

var errSSOOnly = errf(http.StatusForbidden, "sso_only")

// ssoOnly reports whether single sign-on is the only way to sign in: the admin
// switched it on for the provider that is configured now, and the environment
// does not overrule it. Without a working configuration, or with another
// issuer (no account is linked there), it does not apply.
func (s *Server) ssoOnly(st store.InstanceSettings) bool {
	sp := s.cur().sso
	return sp != nil && !s.ssoOnlyOff && st.SSOOnlyIssuer != "" && st.SSOOnlyIssuer == sp.Issuer()
}

// localLoginClosed is ssoOnly for a request: errSSOOnly while it is on. An
// unreadable setting keeps the door closed (the error is returned).
func (s *Server) localLoginClosed(ctx context.Context) error {
	if s.cur().sso == nil {
		return nil
	}
	st, err := s.st.InstanceSettings(ctx)
	if err != nil {
		return err
	}
	if s.ssoOnly(st) {
		return errSSOOnly
	}
	return nil
}

// ssoOnlyChange checks a request to switch SSO-only and returns the value to
// store. Switching it on needs the admin's own recent trip to the provider.
func (s *Server) ssoOnlyChange(ctx context.Context, c *call, on bool) (*string, error) {
	issuer := ""
	if on {
		sp := s.cur().sso
		if sp == nil {
			return nil, errf(http.StatusConflict, "sso_disabled")
		}
		if s.ssoOnlyOff {
			return nil, errConfigLocked
		}
		id, err := s.st.SSOIdentityForUser(ctx, c.user.ID, sp.Issuer())
		if errors.Is(err, store.ErrNotFound) {
			return nil, errf(http.StatusConflict, "sso_not_linked")
		} else if err != nil {
			return nil, err
		}
		if s.now().Sub(id.LastUsedAt) > ssoProofWindow {
			return nil, errf(http.StatusConflict, "sso_not_proven")
		}
		issuer = sp.Issuer()
	}
	return &issuer, nil
}

// dropSSOOnly switches SSO-only off after the provider settings changed: what
// was proven to work is no longer what is configured.
func (s *Server) dropSSOOnly(ctx context.Context, c *call) error {
	before, err := s.st.InstanceSettings(ctx)
	if err != nil || before.SSOOnlyIssuer == "" {
		return err
	}
	if err := s.st.UpdateInstanceSettings(ctx, store.SettingsUpdate{SSOOnlyIssuer: new(string)}); err != nil {
		return err
	}
	s.ssoOnlyAlert(ctx, c, false)
	return nil
}

func (s *Server) ssoOnlyAlert(ctx context.Context, c *call, on bool) {
	state := "off"
	if on {
		state = "on"
	}
	s.adminChangeAlert(ctx, c, store.AuditSSOOnlyChanged, state, "securityssoonly"+state, false, map[string]string{"state": state})
}

// AllowPasswordLogin switches SSO-only off from the command line
// (`gunkly admin allow-password-login`) and tells the admins. A running server
// follows at once: it reads the setting on every sign-in. It returns false
// when there was nothing to switch off.
func (s *Server) AllowPasswordLogin(ctx context.Context) (bool, error) {
	if err := s.applyConfig(ctx); err != nil { // whether email works, for the alert
		return false, err
	}
	st, err := s.st.InstanceSettings(ctx)
	if err != nil || st.SSOOnlyIssuer == "" {
		return false, err
	}
	if err := s.st.UpdateInstanceSettings(ctx, store.SettingsUpdate{SSOOnlyIssuer: new(string)}); err != nil {
		return false, err
	}
	s.securityAlert(ctx, nil, securityAlert{event: store.AuditSSOOnlyCLI, mail: "securityssoonlycli", period: time.Minute,
		params: map[string]string{"time": s.now().UTC().Format("2006-01-02 15:04 UTC")}})
	return true, nil
}

// instanceSSO is what the sign-in page needs to know about single sign-on.
type instanceSSO struct {
	Name string `json:"name"`
	// Only: there is no other way to sign in. Auto: go to the provider without
	// showing the sign-in page first.
	Only   bool            `json:"only,omitempty"`
	Auto   bool            `json:"auto,omitempty"`
	Button store.SSOButton `json:"button"`
	Logo   string          `json:"logo,omitempty"` // path under /api/v1, changes with the logo
}

func (s *Server) instanceSSO(ctx context.Context, st store.InstanceSettings) instanceSSO {
	return instanceSSO{Name: s.ssoName(ctx), Only: s.ssoOnly(st), Auto: st.SSOAuto, Button: st.SSOButton, Logo: ssoLogoPath(st)}
}

func ssoLogoPath(st store.InstanceSettings) string {
	if st.SSOLogoID == "" {
		return ""
	}
	return "/sso/logo?v=" + st.SSOLogoID
}

// ssoLogo serves the button's logo. Public, like the sign-in page it is on.
func (s *Server) ssoLogo(w http.ResponseWriter, r *http.Request, _ *call) error {
	if s.cur().sso == nil {
		return errNotFound
	}
	b, err := s.st.SSOLogo(r.Context())
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "image/png") // checked on upload; nosniff is set for every response
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	_, err = w.Write(b)
	return err
}

// adminSetSSOLogo stores the logo: {"png": "<base64>"}. Only a PNG that really
// decodes is accepted (the admin page converts other images to one).
func (s *Server) adminSetSSOLogo(w http.ResponseWriter, r *http.Request, c *call) error {
	var in struct {
		PNG string `json:"png"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	b, err := base64.StdEncoding.DecodeString(in.PNG)
	if err != nil || len(b) == 0 || len(b) > ssoLogoMaxBytes {
		return errf(http.StatusBadRequest, "logo_invalid")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b)) // the size first: decoding allocates it
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > ssoLogoMaxSide || cfg.Height > ssoLogoMaxSide {
		return errf(http.StatusBadRequest, "logo_invalid")
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		return errf(http.StatusBadRequest, "logo_invalid")
	}
	return s.saveSSOLogo(w, r, c, b)
}

func (s *Server) adminDeleteSSOLogo(w http.ResponseWriter, r *http.Request, c *call) error {
	return s.saveSSOLogo(w, r, c, nil)
}

func (s *Server) saveSSOLogo(w http.ResponseWriter, r *http.Request, c *call, b []byte) error {
	ctx := r.Context()
	if err := s.st.SetSSOLogo(ctx, b); err != nil {
		return err
	}
	s.audit(ctx, c, c.user.ID, store.AuditAdminSettings, "", map[string]string{"config": "sso.logo"})
	st, err := s.st.InstanceSettings(ctx)
	if err != nil {
		return err
	}
	return ok(w, map[string]string{"logo": ssoLogoPath(st)})
}

type unlinkedView struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
}

// adminSSOUnlinked lists who could not sign in if single sign-on were the only
// way: the accounts without a link to the configured provider.
func (s *Server) adminSSOUnlinked(w http.ResponseWriter, r *http.Request, _ *call) error {
	sp := s.cur().sso
	if sp == nil {
		return errf(http.StatusConflict, "sso_disabled")
	}
	total, list, err := s.st.UsersWithoutSSO(r.Context(), sp.Issuer(), ssoUnlinkedShown)
	if err != nil {
		return err
	}
	out := make([]unlinkedView, 0, len(list))
	for _, u := range list {
		out = append(out, unlinkedView(u))
	}
	return ok(w, map[string]any{"count": total, "users": out})
}
