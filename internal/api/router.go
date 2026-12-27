package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// authLevel is who may call a route. The zero value is deliberately invalid
// so a route cannot be registered without choosing one.
type authLevel int

const (
	authUnset     authLevel = iota
	authPublic              // anyone
	authSession             // any signed-in user
	authHousehold           // signed-in member of {hh} with at least minRole
	authAdmin               // signed-in instance admin
	authMetrics             // bearer token from GUNKLY_METRICS_TOKEN (the /metrics scrape endpoint)
	authBearer              // an API token (ADR 0014), any scope; no session (GET /api/v1/token)
	authMCP                 // an API token or OAuth access token, any scope, any method; no cookies, no CSRF; the MCP endpoint (ADR 0015) checks scopes per tool
	authClient              // an OAuth client (register, token, revoke; ADR 0016): POST only, no cookies read, no CSRF (nothing ambient), per-IP rate limit; credentials are in the body
)

// tokenNone is the explicit declaration that API tokens may not call a route.
// Session, household and admin routes must declare either it or the one scope
// a token needs (policy.token); an empty declaration fails at start-up.
const tokenNone = "none"

// policy is the access declaration every route carries. The router enforces
// it before the handler runs; a fitness test walks the route table.
type policy struct {
	auth    authLevel
	minRole store.Role // authHousehold only
	stepUp  bool       // requires re-verification within stepUpWindow
	rate    string     // rate-limit bucket keyed by client IP; "" = none
	// token is the API token scope a bearer request needs on this route, or
	// tokenNone. Effective permission is the scope AND the token owner's
	// current role in the household (minRole).
	token string
	// tokenAuth marks a public route whose credential is an unguessable token
	// in the URL (mark-done links). Unsafe methods skip the cookie CSRF
	// double-submit, which cannot apply without a session, and get the
	// cross-site request check only (crossSiteOK).
	tokenAuth bool
	// bodyLimit overrides the default request body cap (maxBodyBytes) for
	// routes that take uploads; 0 = default.
	bodyLimit int64
	// oauth marks a route that exists only while the OAuth setting is on (ADR
	// 0016): otherwise it answers 404 like an unknown path, before anything
	// else is looked at.
	oauth bool
	// webhooks marks a route that exists only while the webhooks_enabled
	// instance setting is on (ADR 0017): otherwise it answers 404 like an
	// unknown path, before anything else is looked at.
	webhooks bool
	// sso marks a route that exists only while single sign-on is configured
	// (and never in hosted mode; ADR 0018): otherwise it answers 404 like an
	// unknown path, before anything else is looked at.
	sso bool
	// localLogin marks a public route that signs in (or makes it possible to)
	// without the single sign-on provider: while SSO-only is on it answers 403
	// sso_only before anything else is looked at (ADR 0020).
	localLogin bool
	// formCSRF is the CSRF check of an HTML form post: the CSRF cookie (gunkly_csrf, __Host- prefixed on https at the root path)
	// must equal the hidden "csrf" form field (a form cannot set the header
	// the SPA uses), plus the cross-site request check. The handler reads the
	// session cookie itself (public routes only).
	formCSRF bool
}

var (
	public  = policy{auth: authPublic}
	session = policy{auth: authSession}
	admin   = policy{auth: authAdmin}
	// metricsToken is the scrape endpoint's policy: no session, no CSRF (GET
	// only); a constant-time bearer token compare and a per-IP rate limit.
	metricsToken = policy{auth: authMetrics, rate: rateMetrics}
)

func publicRateLimited(bucket string) policy { return policy{auth: authPublic, rate: bucket} }

func household(min store.Role) policy { return policy{auth: authHousehold, minRole: min} }

func (p policy) withStepUp() policy { p.stepUp = true; return p }

func (p policy) withRate(bucket string) policy { p.rate = bucket; return p }

// withBodyLimit raises the request body cap for this route (uploads).
func (p policy) withBodyLimit(n int64) policy { p.bodyLimit = n; return p }

// withToken lets API tokens carrying scope call the route.
func (p policy) withToken(scope string) policy { p.token = scope; return p }

// noToken declares that API tokens may never call the route.
func (p policy) noToken() policy { p.token = tokenNone; return p }

// withTokenAuth declares the route authenticated by a URL token (see policy).
func (p policy) withTokenAuth() policy { p.tokenAuth = true; return p }

// oauthOnly makes the route exist only while OAuth is enabled.
func (p policy) oauthOnly() policy { p.oauth = true; return p }

// ssoOnly makes the route exist only while single sign-on is configured.
func (p policy) ssoOnly() policy { p.sso = true; return p }

// closedBySSO closes the route while single sign-on is the only way to sign in.
func (p policy) closedBySSO() policy { p.localLogin = true; return p }

// webhooksOnly makes the route exist only while webhooks are enabled.
func (p policy) webhooksOnly() policy { p.webhooks = true; return p }

// withFormCSRF declares an HTML form post protected by the form-field CSRF check.
func (p policy) withFormCSRF() policy { p.formCSRF = true; return p }

// Rate-limit buckets (login-attempt rate from internal/limits unless overridden in
// bucketRates).
const (
	rateLogin    = "login"
	rateSetup    = "setup"
	rateTwoFA    = "2fa"
	ratePassword = "password"
	rateInvite   = "invite"
	rateMarkDone = "markdone" // unauthenticated mark-done pages
	rateICal     = "ical"     // unauthenticated calendar feeds (apps poll)
	rateTest     = "test"     // test notifications, per user
	rateTransfer = "transfer" // data export and import, per IP
	rateMetrics  = "metrics"  // /metrics scrapes (and token guesses), per IP
	rateVerify   = "verify"   // email verification links
	rateReset    = "reset"    // password reset request and confirm
	rateSignup   = "signup"   // sign-up and its proof-of-work challenge
	rateEmail    = "email"    // authenticated actions that send email
	rateTokenIP  = "tokenip"  // bearer requests, per client IP (also bounds token guessing)
	rateToken    = "token"    // bearer requests, per token
	rateOAuthReg = "oauthreg" // OAuth dynamic client registration (ADR 0016)
	rateOAuthTok = "oauthtok" // OAuth token and revocation endpoints
	rateOAuthAut = "oauthaut" // OAuth authorization (consent) pages
	rateSSO      = "sso"      // single sign-on start, callback, link and step-up (ADR 0018)
	ratePasskey  = "passkey"  // passkey ceremonies without a session (sign-in, second factor options)

	rateUserWrite      = "uwrite" // authenticated non-GET requests, per user
	rateHouseholdWrite = "hwrite" // household write requests, per household
)

// bucketRates gives the unauthenticated link buckets their own rate per IP:
// several people may sit behind one NAT and calendar apps poll, while login
// stays at the strict default.
var bucketRates = map[string]int{
	rateMarkDone: limits.MarkDonePerMinute, rateMetrics: limits.MetricsPerMinute, rateTransfer: limits.TransfersPerMinute, rateICal: limits.ICalPerMinute,
	rateVerify: 20, rateReset: 10, rateSignup: 20, rateEmail: 10, ratePasskey: 20, rateSSO: 20,
	rateUserWrite: limits.UserWritesPerMinute, rateHouseholdWrite: limits.HouseholdWritesPerMinute,
	rateToken: limits.TokenRequestsPerMinute, rateTokenIP: limits.TokenIPPerMinute,
	rateOAuthReg: limits.OAuthRegisterPerMinute, rateOAuthTok: limits.OAuthTokenPerMinute, rateOAuthAut: limits.OAuthAuthorizePerMinute,
}

// bucketBursts overrides the bucket capacity where it differs from one minute of tokens.
var bucketBursts = map[string]int{rateUserWrite: limits.UserWriteBurst, rateHouseholdWrite: limits.HouseholdWriteBurst,
	rateToken: limits.TokenBurst, rateTokenIP: limits.TokenIPBurst}

type route struct {
	pattern string
	policy  policy
}

// call is the per-request context handed to handlers.
type call struct {
	user store.User      // zero unless the policy requires a session or API token (then the token's owner)
	sess store.Session   // zero unless the policy requires a session
	tok  *store.APIToken // set when authenticated by an API token, else nil
	hh   string          // {hh} path value for household routes
	lang string          // the browser's first language, "" when it names none
	ip   string          // client address, for audit
	rip  string          // rate-limit identity (IPv6 collapsed to /64)
}

func (c *call) actor() store.Actor { return store.Actor{UserID: c.user.ID} }

type handlerFunc func(w http.ResponseWriter, r *http.Request, c *call) error

// handle registers pattern with its policy. Panics on an invalid
// declaration so mistakes fail at start-up, not in production traffic.
func (s *Server) handle(pattern string, p policy, h handlerFunc) {
	if err := p.validate(pattern); err != nil {
		panic(err)
	}
	s.routes = append(s.routes, route{pattern: pattern, policy: p})
	if p.bodyLimit > 0 {
		s.bodyLimits[pattern] = p.bodyLimit
	}
	s.mux.Handle(pattern, s.enforce(p, h))
}

func (p policy) validate(pattern string) error {
	hasHH := strings.Contains(pattern, "{hh}")
	switch {
	case p.auth <= authUnset || p.auth > authClient:
		return fmt.Errorf("api: route %q has no auth policy", pattern)
	case p.auth == authHousehold && (!hasHH || !p.minRole.Valid()):
		return fmt.Errorf("api: household route %q needs {hh} and a minimum role", pattern)
	case p.auth != authHousehold && hasHH:
		return fmt.Errorf("api: route %q names {hh} but is not household-scoped", pattern)
	case p.stepUp && p.auth == authPublic:
		return fmt.Errorf("api: public route %q cannot require step-up", pattern)
	case p.auth == authMetrics && (p.rate == "" || p.stepUp || p.tokenAuth || !strings.HasPrefix(pattern, "GET ")):
		return fmt.Errorf("api: metrics route %q must be a rate-limited GET without step-up", pattern)
	case p.auth >= authSession && p.auth <= authAdmin && p.token == "":
		return fmt.Errorf("api: route %q must declare its API token scope or noToken", pattern)
	case p.token != "" && (p.auth < authSession || p.auth > authAdmin):
		return fmt.Errorf("api: route %q cannot declare an API token scope", pattern)
	case p.token != "" && p.token != tokenNone && (!store.ValidScope(p.token) || p.stepUp || p.auth == authAdmin):
		return fmt.Errorf("api: route %q has an invalid API token scope", pattern)
	case p.auth == authBearer && (p.rate != "" || p.stepUp || !strings.HasPrefix(pattern, "GET ")):
		return fmt.Errorf("api: bearer route %q must be a GET without step-up or its own rate bucket", pattern)
	case p.auth == authMCP && (p.rate != "" || p.stepUp || p.tokenAuth || p.bodyLimit != 0 || !mcpMethod(pattern)):
		return fmt.Errorf("api: MCP route %q must be a POST, GET or DELETE without step-up, its own rate bucket or a raised body cap", pattern)
	case p.auth == authClient && (p.rate == "" || p.stepUp || p.tokenAuth || p.formCSRF || p.bodyLimit != 0 || !strings.HasPrefix(pattern, "POST ")):
		return fmt.Errorf("api: OAuth client route %q must be a rate-limited POST without step-up", pattern)
	case p.auth == authClient && !p.oauth:
		return fmt.Errorf("api: OAuth client route %q must be oauthOnly", pattern)
	case p.oauth && p.auth != authPublic && p.auth != authClient:
		return fmt.Errorf("api: oauthOnly route %q must be public or an OAuth client route", pattern)
	case p.sso && (p.auth != authPublic && p.auth != authSession || p.rate == ""):
		return fmt.Errorf("api: ssoOnly route %q must be public or session and rate limited", pattern)
	case p.localLogin && p.auth != authPublic:
		return fmt.Errorf("api: closedBySSO route %q must be public", pattern)
	case p.webhooks && p.auth != authHousehold:
		return fmt.Errorf("api: webhooksOnly route %q must be household-scoped", pattern)
	case p.formCSRF && (p.auth != authPublic || p.rate == "" || p.tokenAuth || safeMethod(strings.SplitN(pattern, " ", 2)[0])):
		return fmt.Errorf("api: form route %q must be a rate-limited public unsafe route", pattern)
	case p.tokenAuth && (p.auth != authPublic || p.rate == ""):
		return fmt.Errorf("api: token route %q must be public and rate limited", pattern)
	}
	return nil
}

func mcpMethod(pattern string) bool {
	m, _, _ := strings.Cut(pattern, " ")
	return m == http.MethodPost || m == http.MethodGet || m == http.MethodDelete
}

// enforce applies CSRF, rate limiting, authentication, step-up and
// household membership in that order, then runs h.
func (s *Server) enforce(p policy, h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := infoFrom(r)
		info.pattern = r.Pattern
		c := &call{lang: acceptLocale(r), ip: info.ip.String(), rip: ipKey(info.ip)}
		// A bearer token wins over any cookie: the request is authenticated by
		// the token alone, reads and sets no cookies and, since the token is not
		// ambient credential a cross-site page could ride, needs no CSRF check.
		secret, bearer := bearerFrom(r)
		bearer = bearer && p.auth >= authSession && p.auth != authMetrics && p.auth != authClient
		if p.oauth && !s.oauthEnabled(r.Context()) {
			s.fail(w, r, errNotFound) // off: the route does not exist
			return
		}
		if p.sso && s.cur().sso == nil {
			s.fail(w, r, errNotFound) // not configured, or hosted: the route does not exist
			return
		}
		if p.webhooks && !s.webhooksEnabled(r.Context()) {
			s.fail(w, r, errNotFound) // off: the route does not exist
			return
		}
		if p.auth == authMCP {
			// Off: the endpoint does not exist. A browser request (Origin present)
			// must come from this instance's own origin: the MCP spec's DNS
			// rebinding guidance. Clients that are not browsers send no Origin.
			if !s.mcpEnabled(r.Context()) {
				s.fail(w, r, errNotFound)
				return
			}
			if o := r.Header.Get("Origin"); o != "" && !s.sameOrigin(o, r) {
				s.fail(w, r, errf(http.StatusForbidden, "origin_not_allowed"))
				return
			}
		}
		if !safeMethod(r.Method) && !bearer && p.auth != authMCP && p.auth != authClient && !s.requestOK(p, r) {
			s.fail(w, r, s.csrfError(r))
			return
		}
		if p.rate != "" && !s.allow(w, p.rate+":ip:"+c.rip) {
			return
		}
		if p.localLogin {
			if err := s.localLoginClosed(r.Context()); err != nil {
				s.fail(w, r, err)
				return
			}
		}
		switch {
		case bearer:
			if !s.authenticateBearer(w, r, c, p, secret) {
				return
			}
		case p.auth == authBearer || p.auth == authMCP:
			s.failBearer(w, r)
			return
		case p.auth == authClient:
		case p.auth == authMetrics:
			if !s.cur().metricsOn {
				s.fail(w, r, errNotFound) // no token configured: the route does not exist
				return
			}
			if !s.metricsAuthorized(r) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="gunkly-metrics"`)
				s.fail(w, r, errUnauthenticated)
				return
			}
		case p.auth >= authSession:
			ss, u, ok, err := s.authenticate(w, r)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if !ok {
				s.fail(w, r, errUnauthenticated)
				return
			}
			c.sess, c.user = ss, u
			if p.auth == authAdmin && !u.IsAdmin {
				s.fail(w, r, errForbidden)
				return
			}
			if !safeMethod(r.Method) {
				if !s.allow(w, rateUserWrite+":user:"+u.ID) {
					return
				}
			}
			if p.stepUp && (ss.StepUpAt.IsZero() || s.now().Sub(ss.StepUpAt) > stepUpWindow) {
				s.fail(w, r, errStepUp)
				return
			}
		}
		if p.auth == authHousehold {
			c.hh = r.PathValue("hh")
			if !isID(c.hh) {
				s.fail(w, r, errNotFound) // like an unknown household
				return
			}
			if c.tok != nil {
				if _, ok := c.tok.Household(c.hh); !ok {
					s.fail(w, r, errNotFound) // not bound, or the owner left: like an outsider
					return
				}
			}
			// Defence in depth: the store re-checks membership in the same
			// transaction as the data access.
			role, err := s.st.Role(r.Context(), c.actor(), c.hh)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if !role.AtLeast(p.minRole) {
				s.fail(w, r, store.ErrForbidden)
				return
			}
			// Hosted: an invited account (exempt from the gate at
			// registration) cannot reach household data until it has a
			// verified address and a second factor.
			if s.hosted {
				if err := s.requireAccess(r.Context(), c.user); err != nil {
					s.fail(w, r, err)
					return
				}
			}
			// Charged only once the caller may write here, so outsiders
			// cannot drain a household's bucket.
			if !safeMethod(r.Method) && !s.allow(w, rateHouseholdWrite+":hh:"+c.hh) {
				return
			}
		}
		if err := h(w, r, c); err != nil {
			s.fail(w, r, err)
		}
	})
}

// isID reports whether v has the form of a public ID (ids.New: a lowercase
// UUID), so arbitrary path values never reach the store or the limiter.
func isID(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case '0' <= c && c <= '9', 'a' <= c && c <= 'f':
		default:
			return false
		}
	}
	return true
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// Session timing constants. The idle and absolute lifetimes are instance
// settings (see sessionLifetimes).
const (
	sessionTouchEvery = 5 * time.Minute
	stepUpWindow      = 15 * time.Minute
)
