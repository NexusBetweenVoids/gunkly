# 0020. Single sign-on as the only way in, automatic sign-in and the button

Status: Accepted. Replaces the sentence in ADR 0018 that there is no "SSO only" switch.

## Context

People who run an identity provider want it to be the only way in: one place to switch an account off, one multi-factor policy. They also want visitors to skip Gunkly's sign-in page and the button to look like the rest of their services. ADR 0018 left SSO-only out because a broken provider would lock everybody out, the administrator included.

## Decision: SSO-only

**What it closes.** An admin setting (Administration, Sign-up & sign-in; self-hosted only, like SSO itself). While it is on, every public route that can let someone in without the provider carries the policy flag `closedBySSO` and answers `403 sso_only` before anything else is looked at: password sign-in, passkey sign-in and second step, password reset, sign-up and registration with an invite. Confirming an email address no longer signs in. A fitness test walks the route table, so a new public route has to be classified. The check reads the setting from the database on every such request; if it cannot be read, the door stays closed.

**What it leaves alone.** Existing sessions, API tokens, OAuth grants, feeds, and step-up with a password or passkey. Step-up is not a way in, and it lets an admin who is still signed in switch SSO-only off while the provider is down.

**Switching it on** needs step-up and the admin's own identity at the provider, confirmed there within the last ten minutes (linking, signing in or a step-up through the provider), so a configuration that does not work cannot be locked in. The screen first lists the accounts that are not linked: they could not sign in any more, or would get a second, empty account when account creation is on. Unlinking is refused while it is on (`409 sso_only_unlink`).

**Tied to the issuer.** The stored value is the issuer it was tested with. With another issuer, or without a working SSO configuration, it does not apply: no account is linked there. Changing the provider's settings in Administration switches it off, since what was tested is no longer what is configured.

**The way back** needs access to the server:
- `gunkly admin allow-password-login`: takes effect at once in a running server.
- `GUNKLY_SSO_ONLY=false` and a restart, for hosts where running a command in the container is awkward (the image has no shell). The variable can only be `false`: switching on has to go through the test above.

Switching it on or off is an audited security alert that is emailed to the admins; so is the command.

*Rejected:* a recovery link or code (a standing way around the provider, as strong as wherever it is kept), and falling back to passwords when the provider cannot be reached (an attacker could take the provider down to get the weaker door back).

## Decision: automatic sign-in

A separate setting. The web app sends a signed-out visitor who would see the sign-in page straight to the provider, with the page they wanted as `next`. The sign-in page still shows after signing out (the provider would sign them right back in), when an attempt ended in an error, at `/signin?auto=0`, and when the previous automatic attempt in this tab was less than 15 seconds ago (a session that does not stick must not become a redirect loop).

## Decision: the button

Text, logo, colours per theme and whether it stands above the password form. Values, not CSS: colours must be `#rrggbb`, and the page sets them as custom properties from script, so the content security policy stays as it is. Free CSS was rejected: it could hide or fake parts of the page that asks for passwords, and it would break with every change of our markup. The screen warns when text and background are too close (WCAG AA).

The logo is stored in the database (so backups have it) as a PNG of at most 64 KB that the server decoded to check it. The admin's browser turns other formats, SVG included, into that PNG; the server never stores or serves SVG. It is public, like the page it is on. Logos by URL were rejected: the policy blocks external images, and they would tell a third party who opens the sign-in page.

## Consequences

- With SSO-only on, people without a linked account cannot connect one themselves (that takes a password sign-in), and someone with an invite can only join when account creation is on.
- Whoever controls the server's command line can bring passwords back. They could already reset any password.
- Google and Apple as ready-made providers were looked at and left for later: they need several providers at once, and neither can be relied on to ask a user to sign in again for step-up.
