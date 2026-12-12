package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/NexusBetweenVoids/gunkly/internal/sso"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// The offer to link after a first single sign-on (ADR 0018). Someone signs in
// through the provider, no account is linked, so they sign in with their
// password: most people then expect the two to be connected. Gunkly asks.
//
// The provider user rides in a sealed cookie, in two steps. The callback
// writes it without a session: worth nothing yet. A full sign-in (password and
// second factor, or a passkey) in the same browser seals it again for the new
// session, and only that session can accept it, once. That is why accepting
// needs no step-up: a stolen session cannot get an offer for an identity of
// the thief's choice, since offers are only bound while signing in.
//
// On a shared computer the provider user may be someone else, so the answer
// says who it is and nothing is ever linked without asking.

const (
	ssoOfferCookie = "gunkly_sso_offer"
	ssoOfferTTL    = 10 * time.Minute
	ssoOfferMax    = 3500 // sealed size that surely fits a cookie
)

type ssoOffer struct {
	Issuer    string `json:"i"`
	Subject   string `json:"s"`
	Account   string `json:"a"`           // shown to the user
	SessionID string `json:"b,omitempty"` // empty until a sign-in binds it
	Expires   int64  `json:"e"`
}

type ssoOfferView struct {
	Account string `json:"account"`
}

func (s *Server) setSSOOffer(w http.ResponseWriter, value string, maxAge int) {
	//nolint:gosec // G124: Secure follows BASE_URL; HttpOnly and SameSite=Lax are set
	http.SetCookie(w, &http.Cookie{Name: ssoOfferCookie, Value: value, Path: s.path("/api/v1"), HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

// sealSSOOffer stores the offer for ssoOfferTTL from now; false if it cannot.
func (s *Server) sealSSOOffer(w http.ResponseWriter, o ssoOffer) bool {
	o.Expires = s.now().Add(ssoOfferTTL).Unix()
	b, err := json.Marshal(o)
	if err != nil {
		return false
	}
	v := s.keyring.Encrypt(b, []byte("sso-offer"))
	if len(v) > ssoOfferMax {
		return false
	}
	s.setSSOOffer(w, v, int(ssoOfferTTL.Seconds()))
	return true
}

// readSSOOffer opens the offer cookie; present says there was one to clear.
func (s *Server) readSSOOffer(r *http.Request) (o ssoOffer, valid, present bool) {
	c, err := r.Cookie(ssoOfferCookie)
	if err != nil {
		return ssoOffer{}, false, false
	}
	if c.Value == "" || len(c.Value) > ssoOfferMax {
		return ssoOffer{}, false, true
	}
	b, err := s.keyring.Decrypt(c.Value, []byte("sso-offer"))
	if err != nil || json.Unmarshal(b, &o) != nil || o.Subject == "" || o.Expires < s.now().Unix() {
		return ssoOffer{}, false, true
	}
	return o, true, true
}

// rememberSSO keeps the provider user no account is linked to, for a sign-in
// that may follow in this browser.
func (s *Server) rememberSSO(w http.ResponseWriter, id sso.Identity) {
	s.sealSSOOffer(w, ssoOffer{Issuer: id.Issuer, Subject: id.Subject, Account: ssoAccount(id)})
}

// offerSSO binds a remembered provider user to the session c just opened and
// returns what to ask, or nil when there is nothing to link.
func (s *Server) offerSSO(w http.ResponseWriter, r *http.Request, c *call) *ssoOfferView {
	o, valid, present := s.readSSOOffer(r)
	if !present {
		return nil
	}
	sp := s.cur().sso
	ctx := r.Context()
	if valid && o.SessionID == "" && sp != nil && sp.Issuer() == o.Issuer {
		_, mine := s.st.SSOIdentityForUser(ctx, c.user.ID, o.Issuer)
		_, taken := s.st.SSOIdentityBySubject(ctx, o.Issuer, o.Subject)
		if errors.Is(mine, store.ErrNotFound) && errors.Is(taken, store.ErrNotFound) {
			o.SessionID = c.sess.ID
			if s.sealSSOOffer(w, o) {
				return &ssoOfferView{Account: o.Account}
			}
		}
	}
	s.setSSOOffer(w, "", -1)
	return nil
}

func (s *Server) acceptSSOOffer(w http.ResponseWriter, r *http.Request, c *call) error {
	sp := s.cur().sso
	if sp == nil {
		return errNotFound // switched off meanwhile
	}
	o, valid, _ := s.readSSOOffer(r)
	s.setSSOOffer(w, "", -1) // works once
	if !valid || o.SessionID != c.sess.ID || o.Issuer != sp.Issuer() {
		return errf(http.StatusConflict, "sso_offer_expired")
	}
	ctx := r.Context()
	if err := s.st.LinkSSO(ctx, c.user.ID, c.sess.ID, o.Issuer, o.Subject); errors.Is(err, store.ErrConflict) {
		return errf(http.StatusConflict, "sso_already_linked")
	} else if err != nil {
		return err
	}
	s.audit(ctx, c, c.user.ID, store.AuditSSOLink, "", nil)
	return noContent(w)
}

func (s *Server) declineSSOOffer(w http.ResponseWriter, _ *http.Request, _ *call) error {
	s.setSSOOffer(w, "", -1)
	return noContent(w)
}

// ssoAccount names a provider user for the question: the first of username,
// email address, name and user ID that is there, without characters that could
// disguise it.
func ssoAccount(id sso.Identity) string {
	for _, v := range []string{id.Username, id.Email, id.Name, id.Subject} {
		v = strings.TrimSpace(strings.Map(func(r rune) rune {
			if !unicode.IsPrint(r) { // control and direction-changing characters
				return -1
			}
			return r
		}, v))
		if v == "" {
			continue
		}
		if r := []rune(v); len(r) > 100 {
			v = string(r[:100]) + "…"
		}
		return v
	}
	return ""
}
