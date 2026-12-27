package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/auth"
	"github.com/NexusBetweenVoids/gunkly/internal/i18n"
	"github.com/NexusBetweenVoids/gunkly/internal/ids"
	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/mail"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// Email verification, email change, password reset and email-code second
// factor (ADR 0008). Every emailed credential is a random single-use token
// stored only as a hash.

// requireEmail answers 404 on instances without email.
func (s *Server) requireEmail() error {
	if !s.emailEnabled() {
		return errNotFound
	}
	return nil
}

// sendVerification emails a verification link for u: for the current address,
// or newEmail for an email change. It returns the wait if an email cap is full
// (then nothing is issued or sent). A new address that another account has gets
// no email, and the caller must not tell: all else is the same. unauth: the request had no session.
func (s *Server) sendVerification(ctx context.Context, c *call, u store.User, newEmail string, unauth bool) (time.Duration, error) {
	ip, acct := "", limits.EmailsAccountHour
	if unauth {
		ip, acct = c.rip, ""
	}
	if wait := s.mailQuota(ctx, u.ID, ip, acct); wait > 0 {
		return wait, nil
	}
	taken := false
	if newEmail != "" {
		var err error
		if taken, err = s.st.EmailTaken(ctx, newEmail, u.ID); err != nil {
			return 0, err
		}
	}
	token := ids.Token()
	if err := s.st.IssueVerifyToken(ctx, u.ID, ids.Hash(token), newEmail, s.now().Add(verifyTTL)); err != nil {
		return 0, err
	}
	if taken {
		return 0, nil // nobody ever sees this token
	}
	s.dispatchMail(ctx, mailRequest{user: u, to: newEmail, kind: "verify", params: map[string]string{
		"link": s.link("/verify-email", token), "hours": strconv.Itoa(int(verifyTTL.Hours()))}, ttl: verifyTTL})
	return 0, nil
}

// sendLoginCode emails the user a fresh second-factor code (replacing any
// earlier one). It returns the wait if an email cap is full. unauth is true
// while signing in; otherwise the code confirms a sensitive action of a
// signed-in user (step-up, approving an app), and the email says so.
func (s *Server) sendLoginCode(ctx context.Context, c *call, u store.User, unauth bool) (time.Duration, error) {
	ip := ""
	if unauth {
		ip = c.rip
	}
	if wait := s.mailQuota(ctx, u.ID, ip, limits.EmailCodesAccountHour); wait > 0 {
		return wait, nil
	}
	challenge, code := ids.New(), auth.GenerateEmailOTP()
	if err := s.st.IssueEmailOTP(ctx, u.ID, challenge, auth.HashEmailOTP(challenge, code), s.now().Add(otpTTL)); err != nil {
		return 0, err
	}
	kind := "otp"
	if !unauth {
		kind = "otpconfirm"
	}
	s.dispatchMail(ctx, mailRequest{user: u, kind: kind, params: map[string]string{
		"code": code, "minutes": strconv.Itoa(int(otpTTL.Minutes()))}, ttl: otpTTL})
	return 0, nil
}

func accepted(w http.ResponseWriter) error {
	writeJSON(w, http.StatusAccepted, map[string]bool{"accepted": true})
	return nil
}

func validToken(t string) bool { return t != "" && len(t) <= 128 }

// verifyEmail consumes the link's token. It needs no session: the link is
// often opened on another device. In hosted mode, 2FA is mandatory, so a user
// without any second factor is enrolled in email codes right here and the
// recovery codes are shown once.
// verifySignInWindow is how young an account must be for its first email
// confirmation to also sign it in (once), on a device that is signed out.
const verifySignInWindow = 24 * time.Hour

// canSignInByVerify: the token confirms a new account's first address (no
// email change, never confirmed before, created within the window) and this
// browser has no session. Then confirming may also sign in, once: opening the
// link proves the mailbox, which a password reset relies on too. Never for an
// account that already has a second factor (or while single sign-on is the only way in): the mailbox alone must not get
// past it, so that account confirms and then signs in normally.
func (s *Server) canSignInByVerify(w http.ResponseWriter, r *http.Request, u store.User, newEmail string) bool {
	if s.localLoginClosed(r.Context()) != nil || newEmail != "" || u.EmailVerified || u.HasSecondFactor() || s.now().Sub(u.CreatedAt) > verifySignInWindow {
		return false
	}
	_, _, signedIn, err := s.authenticate(w, r)
	return err == nil && !signedIn
}

// previewVerifyEmail tells the confirmation page, without using the token,
// whether confirming can also sign in, and as whom (so the person sees which
// account it is before continuing).
func (s *Server) previewVerifyEmail(w http.ResponseWriter, r *http.Request, _ *call) error {
	if err := s.requireEmail(); err != nil {
		return err
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !validToken(in.Token) {
		return errf(http.StatusBadRequest, "invalid_token")
	}
	u, newEmail, err := s.st.PeekVerifyEmail(r.Context(), ids.Hash(in.Token))
	if errors.Is(err, store.ErrNotFound) {
		return errf(http.StatusBadRequest, "invalid_token")
	} else if err != nil {
		return err
	}
	out := map[string]any{}
	if s.canSignInByVerify(w, r, u, newEmail) {
		out["continueAs"] = u.DisplayName
	}
	return ok(w, out)
}

func (s *Server) verifyEmail(w http.ResponseWriter, r *http.Request, c *call) error {
	if err := s.requireEmail(); err != nil {
		return err
	}
	var in struct {
		Token string `json:"token"`
		// SignIn also signs in, when canSignInByVerify allows it (the "Continue as" button).
		SignIn bool `json:"signIn"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !validToken(in.Token) {
		return errf(http.StatusBadRequest, "invalid_token")
	}
	ctx := r.Context()
	signIn := false
	if in.SignIn {
		if pu, newEmail, err := s.st.PeekVerifyEmail(ctx, ids.Hash(in.Token)); err == nil {
			signIn = s.canSignInByVerify(w, r, pu, newEmail)
		}
	}
	codes, hashes := auth.GenerateRecoveryCodes(auth.RecoveryCodeCount)
	u, enrolled, err := s.st.VerifyEmail(ctx, ids.Hash(in.Token), s.hosted, hashes)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return errf(http.StatusBadRequest, "invalid_token")
	case errors.Is(err, store.ErrConflict):
		return errf(http.StatusConflict, "email_unavailable")
	case err != nil:
		return err
	}
	s.audit(ctx, c, u.ID, store.AuditEmailVerify, "", nil)
	if enrolled {
		s.audit(ctx, c, u.ID, store.AuditEmailOTPEnable, "", map[string]string{"via": "verification"})
	}
	out := map[string]any{"verified": true}
	if enrolled {
		out["recoveryCodes"] = codes
	}
	if signIn {
		csrf, err := s.openSession(w, r, c, u)
		if err != nil {
			return err
		}
		s.recordSignin(ctx, r, c, u, map[string]string{"via": "email_verification"})
		out["session"] = sessionView{Authenticated: true, User: viewMe(u), CSRF: csrf}
	}
	return ok(w, out)
}

// resendVerification sends a fresh link to the pending new address, or to the
// current address while it is unverified.
func (s *Server) resendVerification(w http.ResponseWriter, r *http.Request, c *call) error {
	if err := s.requireEmail(); err != nil {
		return err
	}
	ctx := r.Context()
	pending, err := s.st.PendingEmail(ctx, c.user.ID)
	if err != nil {
		return err
	}
	if pending == "" && (c.user.Email == "" || c.user.EmailVerified) {
		return errf(http.StatusConflict, "already_verified")
	}
	wait, err := s.sendVerification(ctx, c, c.user, pending, false)
	if err != nil {
		return err
	}
	if wait > 0 {
		return tooMany(w, wait)
	}
	return accepted(w)
}

// changeEmail starts an email change: a verification link goes to the new
// address and the old one is told. The answer is the same whether or not the
// new address belongs to another account (no oracle); the address only
// changes once its owner opens the link.
func (s *Server) changeEmail(w http.ResponseWriter, r *http.Request, c *call) error {
	if err := s.requireEmail(); err != nil {
		return err
	}
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	email := strings.TrimSpace(in.Email)
	if !mail.PlainAddress(email) || strings.EqualFold(email, c.user.Email) {
		return errInvalid
	}
	ctx := r.Context()
	wait, err := s.sendVerification(ctx, c, c.user, email, false)
	if err != nil {
		return err
	}
	if wait > 0 {
		return tooMany(w, wait)
	}
	if c.user.Email != "" {
		// Best effort: the notice is not worth failing the change for.
		s.queueMail(ctx, c, mailRequest{user: c.user, kind: "emailchange", params: map[string]string{"newEmail": email}})
	}
	s.audit(ctx, c, c.user.ID, store.AuditEmailChange, "", nil)
	return accepted(w)
}

// requestPasswordReset always answers 202, whether or not the login exists,
// has an email, or the caps are full, so it cannot be used to find accounts.
// Unknown logins do the same token work as known ones.
func (s *Server) requestPasswordReset(w http.ResponseWriter, r *http.Request, c *call) error {
	if err := s.requireEmail(); err != nil {
		return err
	}
	var in struct {
		Login string `json:"login"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	login := strings.ToLower(strings.TrimSpace(in.Login))
	if login == "" || len(login) > 254 {
		return errInvalid
	}
	// Per login string over all IPs, so mail bombing one account from many
	// addresses is capped too; over the limit it is silent (still 202).
	throttled := s.rl.allow(rateReset+":acct:"+login) > 0
	// Everything else, including the account lookup, happens in the
	// background for known and unknown logins alike, so the response time
	// reveals nothing.
	ip := c.rip
	s.mailWG.Add(1)
	go func() {
		defer s.mailWG.Done()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), mail.SendTimeout)
		defer cancel()
		if err := s.sendReset(ctx, login, ip, throttled); err != nil {
			s.log.Error("password reset request", "err", err)
		}
	}()
	return accepted(w)
}

// sendReset is the background half of requestPasswordReset. Unknown logins
// run the same steps on a dummy record. The mail counts against the per-IP
// and global caps only, never the account's own bucket (see mailQuota).
func (s *Server) sendReset(ctx context.Context, login, ip string, throttled bool) error {
	token := ids.Token()
	hash := ids.Hash(token)
	u, err := s.st.UserByLogin(ctx, login)
	if errors.Is(err, store.ErrNotFound) {
		s.mailQuota(ctx, "", ip, "") // comparable work; the result is moot
		return nil
	} else if err != nil {
		return err
	}
	if u.Email == "" || throttled {
		return nil
	}
	if !s.hosted && !u.EmailVerified {
		return nil // nobody showed that this mailbox is theirs (hosted accounts cannot do anything before that)
	}
	if wait := s.mailQuota(ctx, u.ID, ip, ""); wait > 0 {
		return nil
	}
	issued, err := s.st.IssueResetToken(ctx, u.ID, hash, s.now().Add(resetTTL))
	if err != nil || !issued {
		return err
	}
	s.dispatchMail(ctx, mailRequest{user: u, kind: "reset", params: map[string]string{
		"link": s.link("/reset-password", token), "hours": strconv.Itoa(int(resetTTL.Hours()))}, ttl: resetTTL})
	return nil
}

// confirmPasswordReset sets a new password with a reset token. The token is
// single use; the store call also signs the account out everywhere and
// deletes its mark-done links, like any password change. Step-up dies with
// the sessions. A second factor, if any, still applies at the next sign-in,
// and passkeys stay registered: the answer counts them (200 instead of 204
// when there are any), and the owner gets an email that lists them.
func (s *Server) confirmPasswordReset(w http.ResponseWriter, r *http.Request, c *call) error {
	if err := s.requireEmail(); err != nil {
		return err
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !validToken(in.Token) {
		return errf(http.StatusBadRequest, "invalid_token")
	}
	ctx := r.Context()
	if err := s.checkNewPassword(ctx, in.Password); err != nil {
		return err
	}
	id, err := s.st.ResetPassword(ctx, ids.Hash(in.Token), s.hashPassword(in.Password))
	if errors.Is(err, store.ErrNotFound) {
		return errf(http.StatusBadRequest, "invalid_token")
	} else if err != nil {
		return err
	}
	s.acct.reset("u:" + id) // the owner proved control of the mailbox
	s.audit(ctx, c, id, store.AuditPasswordReset, "", map[string]string{"via": "email"})
	// Passkeys survive the reset on purpose: like the other second factors they
	// must not fall to whoever controls the mailbox (ADR 0018). A passkey also
	// signs in on its own, though, so the owner is told which ones remain: the
	// count here, and the dates each was added and last used in an email to the
	// account's address (never their names: an attacker may have chosen them).
	pks, err := s.st.ListPasskeys(ctx, id)
	if err != nil {
		return err
	}
	// So do a linked single sign-on user, which signs in on its own too, and calendar feeds.
	left := resetLeftovers{Passkeys: len(pks)}
	if p := s.cur().sso; p != nil {
		if _, err := s.st.SSOIdentityForUser(ctx, id, p.Issuer()); err == nil {
			left.SSO = true
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	if left.Feeds, err = s.st.CountFeeds(ctx, id); err != nil {
		return err
	}
	if u, err := s.st.UserByID(ctx, id); err == nil {
		s.passwordResetDoneMail(ctx, u, pks, left)
	} else {
		s.log.Error("password reset email", "err", err)
	}
	if left.Passkeys == 0 { // also with something else left: the email names it
		return noContent(w) // the answer before 0.16, kept for API clients
	}
	return ok(w, left)
}

// resetLeftovers is what still gives access to an account after a password reset.
type resetLeftovers struct {
	Passkeys int  `json:"passkeys"`
	SSO      bool `json:"sso,omitempty"`
	Feeds    int  `json:"feeds,omitempty"`
}

// passwordResetDoneMail tells the owner their password was reset and lists
// (by date) the passkeys that still sign in to the account without a password, and
// whatever else a reset leaves in place.
func (s *Server) passwordResetDoneMail(ctx context.Context, u store.User, pks []store.Passkey, left resetLeftovers) {
	if u.Email == "" {
		return
	}
	day := func(t time.Time) string { return t.UTC().Format("2006-01-02") }
	passkeys := ""
	if len(pks) > 0 {
		lines := make([]string, 0, len(pks))
		for _, p := range pks {
			used := i18n.T(u.Locale, "mail.passwordreset.never", nil)
			if !p.LastUsedAt.IsZero() {
				used = day(p.LastUsedAt)
			}
			lines = append(lines, i18n.T(u.Locale, "mail.passwordreset.passkey", map[string]string{
				"added": day(p.CreatedAt), "used": used})) // never the name: whoever added the passkey chose it
		}
		passkeys = i18n.T(u.Locale, "mail.passwordreset.passkeys", map[string]string{
			"list": strings.Join(lines, "\n"), "link": s.baseURL + "/settings/security"})
	}
	if left.SSO {
		passkeys += i18n.T(u.Locale, "mail.passwordreset.sso", map[string]string{"link": s.baseURL + "/settings/security"})
	}
	if left.Feeds > 0 {
		passkeys += i18n.T(u.Locale, "mail.passwordreset.feeds", nil)
	}
	s.dispatchMail(ctx, mailRequest{user: u, kind: "passwordreset", params: map[string]string{
		"time": s.now().UTC().Format("2006-01-02 15:04") + " UTC", "passkeys": passkeys,
		"reset": s.baseURL + "/forgot-password"}})
}

// enableEmailOTP makes emailed codes the second factor (replacing TOTP) and
// returns fresh recovery codes.
func (s *Server) enableEmailOTP(w http.ResponseWriter, r *http.Request, c *call) error {
	if err := s.requireEmail(); err != nil {
		return err
	}
	if c.user.EmailOTPEnabled {
		return errf(http.StatusConflict, "email_otp_already_enabled")
	}
	codes, hashes := auth.GenerateRecoveryCodes(auth.RecoveryCodeCount)
	if err := s.st.EnableEmailOTP(r.Context(), c.user.ID, c.sess.ID, hashes); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return errf(http.StatusConflict, "email_not_verified")
		}
		return err
	}
	s.audit(r.Context(), c, c.user.ID, store.AuditEmailOTPEnable, "", nil)
	return ok(w, map[string][]string{"recoveryCodes": codes})
}

// disableEmailOTP turns emailed codes off. Hosted mode requires 2FA, so the
// user must switch to an authenticator app instead.
func (s *Server) disableEmailOTP(w http.ResponseWriter, r *http.Request, c *call) error {
	if !c.user.EmailOTPEnabled {
		return errNotFound
	}
	if s.hosted {
		return errf(http.StatusConflict, "two_factor_mandatory")
	}
	if err := s.st.DisableEmailOTP(r.Context(), c.user.ID, c.sess.ID); err != nil {
		return err
	}
	s.audit(r.Context(), c, c.user.ID, store.AuditEmailOTPDisable, "", nil)
	return noContent(w)
}

// requireAccess is the gate for creating or joining a household. Self-hosted
// instances never require an email address or verification (accounts are
// username and password, ADR 0008). Hosted mode requires a verified email and
// a second factor (2FA is mandatory there; verification enrols email codes
// automatically).
func (s *Server) requireAccess(_ context.Context, u store.User) error {
	if !s.hosted || !s.emailEnabled() { // hosted config enforces email; the check is defensive
		return nil
	}
	if !u.EmailVerified {
		return errf(http.StatusForbidden, "email_not_verified")
	}
	return s.requireTwoFactor(u)
}

// requireVerifiedEmail: on a hosted instance, personal notification channels
// and push subscriptions wait until the address is confirmed (BB-04), so an
// account nobody has proven they own cannot send messages anywhere.
func (s *Server) requireVerifiedEmail(u store.User) error {
	if s.hosted && s.emailEnabled() && !u.EmailVerified {
		return errf(http.StatusForbidden, "email_not_verified")
	}
	return nil
}

func (s *Server) requireTwoFactor(u store.User) error {
	if s.hosted && !u.HasSecondFactor() {
		return errf(http.StatusForbidden, "two_factor_setup_required")
	}
	return nil
}
