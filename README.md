<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-dark.jpg">
  <img alt="Gunkly — recurring household chores and home maintenance" src="docs/assets/banner-light.jpg" width="100%">
</picture>

<p align="center">
  <a href="https://github.com/NexusBetweenVoids/gunkly/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/NexusBetweenVoids/gunkly/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/NexusBetweenVoids/gunkly/actions/workflows/codeql.yml"><img alt="CodeQL" src="https://github.com/NexusBetweenVoids/gunkly/actions/workflows/codeql.yml/badge.svg?branch=main"></a>
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-345461"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/NexusBetweenVoids/gunkly?logo=go&color=345461"></a>
  <a href="web/package.json"><img alt="Svelte 5" src="https://img.shields.io/badge/Svelte-5-345461?logo=svelte&logoColor=white"></a>
  <img alt="SQLite or PostgreSQL" src="https://img.shields.io/badge/database-SQLite%20%7C%20PostgreSQL-345461?logo=postgresql&logoColor=white">
  <a href="Dockerfile"><img alt="Distroless container" src="https://img.shields.io/badge/container-distroless%2C%20non--root-345461?logo=docker&logoColor=white"></a>
  <a href="https://github.com/NexusBetweenVoids/gunkly/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/NexusBetweenVoids/gunkly?color=345461"></a>
  <a href="https://hub.docker.com/r/gunkly/gunkly"><img alt="Docker Hub" src="https://img.shields.io/docker/pulls/gunkly/gunkly?logo=docker&logoColor=white&color=345461"></a>
  <a href="docs/ai-assistants.md"><img alt="MCP server built in" src="https://img.shields.io/badge/MCP-built--in-7ba99d"></a>
  <a href="https://github.com/NexusBetweenVoids/gunkly-homeassistant"><img alt="Home Assistant integration" src="https://img.shields.io/badge/Home%20Assistant-integration-345461?logo=homeassistant&logoColor=white"></a>
  <img alt="Installable PWA with Web Push" src="https://img.shields.io/badge/PWA-Web%20Push-345461?logo=pwa&logoColor=white">
  <img alt="Maintained with AI" src="https://img.shields.io/badge/maintained%20with-AI-7ba99d">
  <img alt="No telemetry" src="https://img.shields.io/badge/telemetry-none-7ba99d">
</p>

A self-hostable, **AI-friendly** chore tracker for recurring household chores and home maintenance (gutters, washing-machine filter, descaling the kettle). Flexible schedules, optional reminders on your own messaging services, and a calm interface on phone and desktop. One Go binary, one container, SQLite or Postgres. No telemetry.

- **Works with AI assistants:** a built-in [MCP server](docs/ai-assistants.md) lets AI assistants that support MCP — such as Claude, Gemini CLI, Cursor and VS Code — list, complete, snooze and plan your chores — limited to the households and actions you allow, revocable at any time.
- **Works with your smart home:** a [Home Assistant integration](https://github.com/NexusBetweenVoids/gunkly-homeassistant) adds to-do lists, sensors and a calendar; a scoped REST API covers the rest.
- **Built and maintained with AI, openly:** most of the code, tests and docs are written by AI coding agents working from a public plan and strict rules ([AGENTS.md](AGENTS.md)), with a human maintainer deciding scope and reviewing. Every change has to pass the same automated gates — tests on SQLite and Postgres, linting, security scanning (CodeQL, govulncheck, ZAP), accessibility checks and independent AI security reviews. If you find something an AI or a human missed, please [report it](SECURITY.md).

**Status: early release.** Expect rough edges; please [report issues](https://github.com/NexusBetweenVoids/gunkly/issues). Back up before upgrading; to control when you upgrade, pin a version tag (for example `:0.7`) instead of `latest`.

## Screenshots

| Home, phone (light) | Home, phone (dark) |
|-|-|
| <img alt="Home screen on a phone, light theme: overdue and today's chores as two-line rows with round check buttons" src="docs/assets/screens/home-phone-light.png" width="270"> | <img alt="Home screen on a phone, dark theme" src="docs/assets/screens/home-phone-dark.png" width="270"> |

| Calendar, desktop (dark) | Chore editor, desktop (light) |
|-|-|
| <img alt="Month calendar with a red count on past days with open chores, and the selected day's chores with Done buttons" src="docs/assets/screens/calendar-desktop-dark.png" width="420"> | <img alt="Edit chore form: name, people taking turns, then rows for area, repeat and reminders" src="docs/assets/screens/chore-editor-desktop-light.png" width="420"> |

| Calendar, phone (light) | Chore detail, phone (light) |
|-|-|
| <img alt="Month calendar on a phone with the selected day's chores listed below" src="docs/assets/screens/calendar-phone-light.png" width="270"> | <img alt="A chore's page on a phone: next date, area, repeat, people and reminders, a Done button with snooze, skip and pause, and its history with a note" src="docs/assets/screens/chore-detail-phone-light.png" width="270"> |

| Sign-in & security, desktop (light) | Household people, desktop (light) |
|-|-|
| <img alt="Settings, Sign-in and security: a verdict line saying the account is protected by a password and a passkey, then every way to sign in with its state and one action" src="docs/assets/screens/account-security-desktop-light.png" width="420"> | <img alt="Settings, the household's People: members with their role and Remove, then a form to create an invite link and the active invites" src="docs/assets/screens/household-desktop-light.png" width="420"> |

| Notifications, phone (dark) | Invite link, phone (light) |
|-|-|
| <img alt="Settings, Notifications on a phone: a status line saying reminders come by email, then this device, email and messaging apps with their state" src="docs/assets/screens/notifications-phone-dark.png" width="270"> | <img alt="An invite link opened on a phone: Join Maple Street 12, Alex invited you, and a form to create an account" src="docs/assets/screens/invite-phone-light.png" width="270"> |

All screenshots show synthetic demo data.

## Features

**Chores and schedules**
- Recurring (every N days, weeks or months, or a calendar rule such as "every Saturday" or "every April and October") and one-off chores.
- Next due date from completion or from the scheduled date; monthly rules on the 29th to 31st fall on the month's last day; time zone and DST aware.
- Assignees (none, one or many); one completion by anyone completes it for everyone. Optionally take turns: the turn, and its reminders, rotate through the assignees.
- Snooze, skip once, pause, archive; undo right after completing, revert later from history; optional areas (off by default), notes, link, starter templates.
- Home screen grouped Overdue / Today / This week / Later, with "Mine / Everyone" (and area filters if you turn areas on).
- Optional [AI chore suggestions](docs/ai-chore-suggestions.md): describe chores in your own words and review what the AI proposes; works with a paid OpenAI-compatible API or a model on your own network (off by default).

**Reminders and notification channels**
- Per chore: before due, on the due date, repeating while overdue (at most once per 24 h); household presets and quiet hours, plus personal quiet hours (deferred, not dropped); per-user mutes.
- Channels per user and per household through [Shoutrrr](https://shoutrrr.nickfedor.com/) (guided setup for the common apps, no URLs to write): Discord, Slack, Telegram, Pushover, Pushbullet, Google Chat and ntfy.sh on by default; self-hosted ntfy, generic webhook, SMTP, MQTT, Matrix, Gotify and more can be enabled by the admin.
- Built-in Web Push to browsers and installed PWAs; no third-party account needed.
- Scoped API tokens for Home Assistant, scripts and AI assistants (see Integrations / API tokens).
- Optional signed outgoing webhooks for chore events (off by default, admin switch; see [Outgoing webhooks](#outgoing-webhooks)).
- Reminders carry a mark-done link (confirmation page, single use, 5-minute undo); delivery log with retries and backoff.

**Calendar and iCal feeds**
- Month and week views by due date.
- Read-only iCal feeds per user and household (Google Calendar, Apple Calendar, Outlook); revocable and regenerable; names, areas and dates only.

**Households, roles and invites**
- Several households per user, each fully isolated. Roles: owner, member, guest (view only, no reminders).
- Expiring, revocable invite links (1 to 100 uses). Optional open sign-up with proof of work (off by default when self-hosted).

**Security and privacy**
- Argon2id passwords, optional TOTP with recovery codes, optional email codes, passkeys (sign in without a password, or as a second factor), single sign-on with your own OpenID Connect provider (self-hosted; [docs/sso.md](docs/sso.md)); step-up checks for sensitive actions; sessions you can list and revoke.
- Notification URLs, TOTP secrets and push keys are encrypted at rest with your own key (`GUNKLY_SECRET_KEYS`, rotatable); other secrets are stored only as hashes.
- Outbound requests go through an SSRF guard with a service allowlist; strict CSP, CSRF protection, rate limits and usage limits.
- No telemetry. The optional update check can be switched off. Account deletion and optional inactive-account clean-up.

**Export and import**
- Per-user data export and household export as JSON; import as a new household or merge into an existing one. See [Export and import](#export-and-import).

**Admin and operations**
- First-run setup code, users (create, reset password, delete with the admin's second factor) and instance settings (limits, sessions, retention, allowed services, sign-up), update notice, CLI recovery (`admin reset-password`, `admin reset-2fa`).
- `/healthz`, `/readyz`, optional Prometheus `/metrics`, consistent backups, `migrate-db` to Postgres, graceful shutdown.
- Languages: English, Dutch, French, German and Spanish, picked from the browser or set per user; see [Translations](#translations). Right-to-left layout is wired in. Installable PWA (no offline mode). WCAG 2.2 AA tested.

## Quick start

Needs Docker with Compose. No checkout needed: make an empty folder, save this as `compose.yml`, and replace the two placeholder values.

```yaml
services:
  gunkly:
    image: gunkly/gunkly:latest   # or pin a version, e.g. :0.7; also on ghcr.io/nexusbetweenvoids/gunkly
    restart: unless-stopped
    ports:
      - "4865:4865"
    environment:
      # Generate with: openssl rand -base64 32   (keep it safe and backed up)
      GUNKLY_SECRET_KEYS: "1:REPLACE_WITH_GENERATED_KEY"
      # The exact address you open Gunkly at (scheme://host[:port], no path),
      # e.g. http://192.168.1.10:4865 — requests from any other address are refused
      GUNKLY_BASE_URL: "http://localhost:4865"
    volumes:
      - gunkly-data:/data
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    stop_grace_period: 40s   # Gunkly drains for up to 30 s on shutdown

volumes:
  gunkly-data:
```

```sh
docker compose up -d
docker compose logs gunkly | grep setup_code   # one-time code to create the admin account
```

Open http://localhost:4865, enter the setup code and create your admin account; a short guide then offers email, single sign-on, AI suggestions and updates (all optional, all changeable later). That's it — no email server needed; see [docs/getting-started.md](docs/getting-started.md) for the next steps. Every other setting is optional and listed in [`.env.example`](.env.example); add them under `environment:`.

Prefer working from a checkout? `compose.sqlite.yml` and `compose.postgres.yml` in this repo do the same with an `.env` file (`cp .env.example .env`).

Keep `GUNKLY_SECRET_KEYS` safe and backed up: it protects stored two-factor secrets and notification URLs, and Gunkly refuses to start without it.

The setup code only works until the first account exists; if you miss it, restart the container for a new one. Put a TLS-terminating reverse proxy in front for anything beyond localhost (Web Push and installing the PWA need HTTPS) and list its address in `GUNKLY_TRUSTED_PROXIES` (see [Behind a reverse proxy](#behind-a-reverse-proxy)).

### Postgres

```sh
# also set POSTGRES_PASSWORD in .env
docker compose -f compose.postgres.yml up -d
```

| Choose | When |
|-|-|
| **SQLite** (default) | One household, family and friends, or a small community instance; one container and simple one-command backups |
| **Postgres** | A larger or public instance; you already run and back up Postgres; you want the database on its own server |

## Behind a reverse proxy

A reverse proxy (Caddy, nginx, Traefik, Nginx Proxy Manager, ...) gives Gunkly HTTPS. Gunkly only believes the client address the proxy forwards (`X-Forwarded-For`, or the standard `Forwarded` header when the request has no `X-Forwarded-For`) when the proxy is listed in `GUNKLY_TRUSTED_PROXIES`. Without it, every request seems to come from the proxy: the activity log and session list show the proxy's address, and the per-address rate limits (sign-in, sign-up, invites) treat all visitors as one, so everyone shares one login limit. Gunkly never trusts a proxy by itself; the Administration page shows a warning with the exact setting to copy when it sees forwarded requests from an address that is not trusted.

<a id="unusual-sign-in-emails"></a>

**Unusual sign-in emails (optional).** With email on, Gunkly can email a user when a sign-in looks unexpected: from a country the account has not signed in from in the last 90 days, or from a hosting/cloud network (a data center or Tor) when earlier sign-ins were not. It never mails the first sign-in of an account, and at most once an hour per account; users can turn it off under Settings, Sign-in & security. It only works when Gunkly can tell where a sign-in came from, with no outside lookups:

- A **country header from a trusted proxy**: `GUNKLY_GEOIP_COUNTRY_HEADER` (default `CF-IPCountry`, which Cloudflare sets; `off` disables it). It is only believed when the request comes through a proxy in `GUNKLY_TRUSTED_PROXIES`. `XX` is ignored and `T1` (Tor) counts as an unusual network. `GUNKLY_GEOIP_ASN_HEADER` can name a header carrying the AS number if your proxy adds one.
- **Database files** (read at start, MaxMind `.mmdb` format): `GUNKLY_GEOIP_COUNTRY_DB` and `GUNKLY_GEOIP_ASN_DB`, for example the free [DB-IP Lite](https://db-ip.com/db/lite.php) country and ASN databases ("IP Geolocation by DB-IP", CC BY 4.0, attribution required) or GeoLite2.

Hosting networks are recognised from a built-in list of well-known cloud and VPS AS numbers, so they need the AS number from a header or database; it is a heuristic. Only the country code and a hosting yes/no are stored with the sign-in in the audit log (kept as long as the audit log is). Administration, Sign-up & sign-in shows whether a source is available.

**Find the proxy's address as Gunkly sees it:**

- Proxy on the host (or another machine): its LAN address, for example `192.168.1.1`.
- Proxy in a container on the same Docker network: that network's subnet. Run `docker network inspect <network> | grep Subnet`, for example `172.18.0.0/16`. `172.16.0.0/12` covers all default Docker networks.

```sh
GUNKLY_TRUSTED_PROXIES=192.168.1.1/32                  # one address
GUNKLY_TRUSTED_PROXIES=172.18.0.0/16                   # a Docker network
GUNKLY_TRUSTED_PROXIES=192.168.1.1/32,172.16.0.0/12    # several, comma-separated
```

Only list proxies you control, and make sure Gunkly's port is not reachable except through them. A proxy that sets only `Forwarded` must also remove any `X-Forwarded-For` the client sends. Also set `GUNKLY_BASE_URL` to the public https address (for example `https://chores.example.com`).

**Caddy** sets `X-Forwarded-For` by default:

```
chores.example.com {
	reverse_proxy gunkly:4865
}
```

**nginx:**

```nginx
location / {
	proxy_pass http://gunkly:4865;
	proxy_set_header Host $host;
	proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
	proxy_set_header X-Forwarded-Proto $scheme;
}
```

**Traefik** sets `X-Forwarded-For` by default; point a router at the service on port 4865 (for example with the labels `` traefik.http.routers.gunkly.rule=Host(`chores.example.com`) `` and `traefik.http.services.gunkly.loadbalancer.server.port=4865`).

**Nginx Proxy Manager:** the defaults work; add a proxy host for `gunkly` port `4865` with an SSL certificate.

### Under a path prefix

To serve Gunkly at `https://example.com/gunkly/` instead of a domain root, put the path in `GUNKLY_BASE_URL` (`https://example.com/gunkly`; a trailing slash is optional). The same image works at any prefix. Gunkly then answers **only under the prefix** (`/gunkly/api/v1/...`, `/gunkly/mcp`, `/gunkly/healthz`, ...), and `/` redirects to `/gunkly/`; everything else is `404`. **Your proxy must not strip the prefix**: pass the full path through. Session cookies get `Path=/gunkly`, so two apps on one host do not share them. Links, calendar feeds, emails, the web app manifest and the service worker all carry the prefix, and the single sign-on redirect URI becomes `https://example.com/gunkly/api/v1/auth/oidc/callback`.

```
# Caddy
example.com {
	reverse_proxy /gunkly/* gunkly:4865
	# optional, for OAuth clients that follow RFC 8414/9728 discovery:
	reverse_proxy /.well-known/oauth-authorization-server/gunkly gunkly:4865
	reverse_proxy /.well-known/oauth-protected-resource/gunkly/mcp gunkly:4865
}
```

```nginx
# nginx: no trailing slash or URI on proxy_pass, so the path is passed unchanged
location /gunkly/ {
	proxy_pass http://gunkly:4865;
	proxy_set_header Host $host;
	proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
	proxy_set_header X-Forwarded-Proto $scheme;
}
location = /.well-known/oauth-authorization-server/gunkly { proxy_pass http://gunkly:4865; }
location = /.well-known/oauth-protected-resource/gunkly/mcp { proxy_pass http://gunkly:4865; }
```

```
# Traefik labels: a PathPrefix rule does not strip anything by default
traefik.http.routers.gunkly.rule=Host(`example.com`) && PathPrefix(`/gunkly`)
traefik.http.services.gunkly.loadbalancer.server.port=4865
```

For OAuth (ChatGPT and Claude connectors), RFC 8414 and RFC 9728 put the discovery documents between host and path (`/.well-known/oauth-authorization-server/gunkly`). Gunkly answers those two paths too when your proxy forwards them (the examples above do), and also under the prefix (`/gunkly/.well-known/...`), which is where its `WWW-Authenticate` challenge points. The prefix may have several segments but only letters, digits and `. _ ~ -`. Note that `/.well-known/security.txt` stays under the prefix too.

## Configuration

The server itself is configured through environment variables, all documented with their defaults in [`.env.example`](.env.example). Email, single sign-on, the AI endpoint, the metrics token and the sign-up difficulty can instead be set in the app (Administration), without touching Docker; a variable that is set always wins, and the page shows those settings as a read-only list with one note on how to change them (email counts as set by the environment only with `GUNKLY_EMAIL_ENABLED=true`). The ones you will touch first:

| Variable | Purpose |
|-|-|
| `GUNKLY_SECRET_KEYS` | Required. Encryption keys, `<version>:<base64 32-byte key>` |
| `GUNKLY_BASE_URL` | Public address used in links; add a path to serve under a prefix (`https://example.com/gunkly`, see [Under a path prefix](#under-a-path-prefix)) |
| `GUNKLY_DATABASE_URL` | `sqlite:///data/gunkly.db` or `postgres://...` (the compose files set it) |
| `GUNKLY_TRUSTED_PROXIES` | Reverse-proxy CIDRs/IPs whose `X-Forwarded-For` / `Forwarded` is trusted; see [Behind a reverse proxy](#behind-a-reverse-proxy) |
| `GUNKLY_GEOIP_COUNTRY_HEADER`, `GUNKLY_GEOIP_ASN_HEADER`, `GUNKLY_GEOIP_COUNTRY_DB`, `GUNKLY_GEOIP_ASN_DB` | Optional location source for unusual sign-in emails; see [Unusual sign-in emails](#unusual-sign-in-emails) |
| `GUNKLY_EMAIL_ENABLED` and `GUNKLY_SMTP_*` | Email verification, password reset, email codes (optional; or Administration, Email) |
| `GUNKLY_METRICS_TOKEN` | Enables `/metrics` (or Administration, Connections) |
| `GUNKLY_SECURITY_CONTACT`, `GUNKLY_SECURITY_POLICY` | Serve `/.well-known/security.txt` (RFC 9116) with this contact (`mailto:` or `https:`) and an optional policy link |
| `GUNKLY_OIDC_ISSUER`, `GUNKLY_OIDC_CLIENT_ID`, `GUNKLY_OIDC_CLIENT_SECRET`, `GUNKLY_OIDC_NAME`, `GUNKLY_OIDC_SCOPES` | Single sign-on with an OpenID Connect provider (self-hosted only; or Administration, Sign-up & sign-in; [docs/sso.md](docs/sso.md)) |
| `GUNKLY_AUTO_MIGRATE` | Apply migrations on start (default `true`) |
| `GUNKLY_AI_ENABLED`, `GUNKLY_AI_URL`, `GUNKLY_AI_MODEL`, `GUNKLY_AI_KEY` | AI chore suggestions (optional); also settable in Administration, AI, where a variable set here wins ([docs/ai-chore-suggestions.md](docs/ai-chore-suggestions.md)) |

Limits, sign-up, sessions, retention, allowed notification services and the egress guard are admin settings in the app (Administration: Sign-up & sign-in, Connections, Data & retention, Limits). Limits are grouped by topic and show the default and a Reset only where you changed a value. Recent security events (failed sign-in waves, new admins, switched-off guards and the like) show as a one-line banner with the full list under Users; events you caused yourself are marked "by you".

<p align="center"><img alt="Administration, Users: a one-line banner reading 2 security events in the last 7 days with a Review link, the setup guide link, the Administration sections on the side and the list of users" src="docs/assets/screens/admin-users-desktop-light.png" width="560"></p>

## Backups

Never copy the data volume while Gunkly is running; SQLite's write-ahead log can make the copy corrupt. Use:

```sh
docker compose -f compose.sqlite.yml exec gunkly /gunkly backup - > backup.db
```

The snapshot is consistent while Gunkly runs. Without the `-` argument it is written inside the data volume (`/data/backups`) instead. For Postgres use `pg_dump`. Also keep `GUNKLY_SECRET_KEYS` with the backup: without it encrypted values cannot be read.

**Restore:** stop Gunkly, place the snapshot as `gunkly.db` in the data volume, delete any `gunkly.db-wal` and `gunkly.db-shm` next to it, and start Gunkly. For Postgres use `pg_restore`.

## Upgrading

```sh
docker compose -f compose.sqlite.yml pull
docker compose -f compose.sqlite.yml up -d
```

Pending database migrations are applied on start (`GUNKLY_AUTO_MIGRATE=true`, the default); with SQLite a snapshot is written to `/data/backups/pre-migrate-<timestamp>.db` first. Set it to `false` to apply them yourself with `docker compose -f compose.sqlite.yml run --rm gunkly migrate`. Back up before upgrading. Administration, Updates shows the running version and the latest release (see [Updates](#updates)).

## Switching from SQLite to Postgres

`gunkly migrate-db` copies a SQLite instance into an empty Postgres database and verifies the copy. It needs no secret key (sealed values are copied as stored) and never writes to the SQLite file.

1. Take a backup (`gunkly backup`) and stop Gunkly so nothing changes during the copy.
2. Create an empty Postgres database and role. The target must hold no tables (an empty `schema_migrations` table is fine); the command refuses anything else.
3. If you have just upgraded, start Gunkly once or run `gunkly migrate` so the SQLite database has no pending migrations; the command refuses a source with pending migrations.
4. Run the copy with the Gunkly binary or image, for example `docker compose -f compose.sqlite.yml run --rm --no-deps gunkly /gunkly migrate-db ...` (the Postgres host must be reachable from there, and the SQLite file readable at the path you give):

   ```sh
   gunkly migrate-db --from sqlite:///data/gunkly.db --to 'postgres://gunkly:PASSWORD@db:5432/gunkly?sslmode=disable'
   ```

   It creates the schema at the same version, copies every table in foreign-key order from one consistent read snapshot, then compares per-table row counts and a SHA-256 over the rows (ordered by primary key, values normalised across both databases) inside the same target transaction. It commits only if everything matches; on any mismatch or error nothing is left in the target (rerun after fixing the cause) and the exit status is non-zero.
5. Set `GUNKLY_DATABASE_URL` to the Postgres URL (compose: use `compose.postgres.yml`), keep the same `GUNKLY_SECRET_KEYS`, and start Gunkly. Keep the SQLite file until you are satisfied; it is untouched.

## Monitoring

Set `GUNKLY_METRICS_TOKEN` (or the token under Administration, Connections; 16 or more characters, for example `openssl rand -hex 24`) to serve Prometheus metrics at `/metrics`. Without it the route does not exist. Scrape with the token as a bearer token:

```yaml
scrape_configs:
  - job_name: gunkly
    authorization: {type: Bearer, credentials: <your token>}
    static_configs: [{targets: ['gunkly:4865']}]
```

The series are build info, HTTP requests by route and status class, a request duration histogram, deliveries by channel kind, scheduler tick age, delivery queue depth and open database connections. Nothing is labelled by user or household. Keep `/metrics` off the public internet if you can: block it at your reverse proxy.

When email is on, `/healthz/email` answers 200 normally and 503 while sending has been failing (at least three failed sends within an hour and none succeeded since); point Uptime Kuma or a similar monitor at it to learn that sign-in codes and confirmation links are not arriving. `/readyz` is unaffected. The Administration page shows the same warning.

## Updates

Administration, Updates shows the running version and the latest release with its changelog. Once every 12 hours at most, Gunkly asks the public GitHub release API for the latest release (user agent `gunkly-update-check`, no information about your server) and caches the answer. Switch it off on the same page and Gunkly makes no request at all. Gunkly never updates itself (that would need access to Docker): pull the new image and restart, or set up an optional **Update now** button that asks an updater you run, such as Watchtower; see [Updating Gunkly](docs/updating.md).

## Browser notifications

Under Settings, Notifications, "Turn on reminders on this device" subscribes the browser to Web Push (HTTPS or localhost, and a browser with push support). Messages are encrypted to the browser and delivered through the browser vendor's push service, which sees that a message was sent and when. Push follows the same recipients, mutes and quiet hours as your other channels.

## Integrations / API tokens

Under Settings, "Integrations", create an access token for Home Assistant, a script or an AI assistant (via an MCP server). A token is bound to the households you choose and to the permissions you give it: see and read chores (`chores:read`), mark them done, snooze, skip and pause them, and change whose turn it is on a chore that takes turns (`chores:complete`), and add, change or delete them (`chores:write`). It never exceeds your own role in a household (a guest's token can only read), can expire, is shown once and can be revoked at any time. It can never change members, settings, notification channels or your account.

```sh
curl -H "Authorization: Bearer gk_..." https://gunkly.example.com/api/v1/token
curl -X POST -H "Authorization: Bearer gk_..." https://gunkly.example.com/api/v1/households/<id>/chores/<id>/complete
```

Requests with a token need no cookies or CSRF header. See [api/openapi.yaml](api/openapi.yaml) (`bearerAuth`) and [ADR 0014](docs/adr/0014-api-tokens.md). Treat a token like a password.

## Outgoing webhooks

Gunkly can POST a signed JSON message to a web address when a chore is completed, becomes overdue, is created, changed, deleted, snoozed or skipped, so home automation and scripts can react without polling. Optional and **off by default**: an admin turns it on under Administration, "Connections"; while off nothing is sent and the routes answer 404. Household owners then add webhooks under Settings, the household's Connections, "Webhooks (advanced)" (https addresses only, unless the admin switched the egress guard off for self-hosting). Every request is signed (`Gunkly-Signature: t=<unix>,v1=<HMAC-SHA256 of "<t>.<body>">`, with a per-webhook secret shown once), goes through the egress guard, never follows redirects, retries with backoff and is logged (last 50 per webhook); 20 failures in a row switch the webhook off. Payloads, signature checks in shell, Python and Node, and the retry rules are in [docs/webhooks.md](docs/webhooks.md); design in [ADR 0017](docs/adr/0017-outgoing-webhooks.md).

## Home Assistant

The [Gunkly integration for Home Assistant](https://github.com/NexusBetweenVoids/gunkly-homeassistant) (install it from the Home Assistant Marketplace, or HACS before Home Assistant 2026.11) adds a to-do list per household — ticking an item completes the chore — plus overdue and due-today sensors, a calendar, actions to complete, snooze or skip chores, and an event when a chore becomes overdue. Settings, "Integrations" has a guided setup: a button that opens your Home Assistant (through My Home Assistant) to install the integration from HACS, and a ready-made access token shown with the server address and a button to add the integration. To do it by hand, create an API token with the `chores:read` and `chores:complete` scopes (add `chores:write` to create chores from Home Assistant).

## Use with AI assistants (MCP)

Gunkly has a built-in [MCP](https://modelcontextprotocol.io) server, so an AI assistant can list, complete, snooze, skip and add chores for you. It is the Streamable HTTP endpoint `https://<host>/mcp` and uses an [access token](#integrations--api-tokens) from Settings, "Integrations" (Settings, "AI" walks you through it): give the token only the households and permissions the assistant needs.

Claude Code:

```sh
claude mcp add --transport http gunkly https://<host>/mcp --header "Authorization: Bearer gk_..."
```

Any client that takes a JSON configuration (Claude Desktop through a remote-server connector, Cursor, and others):

```json
{
  "mcpServers": {
    "gunkly": {
      "type": "http",
      "url": "https://<host>/mcp",
      "headers": { "Authorization": "Bearer gk_..." }
    }
  }
}
```

Tools, by the permission they need (the assistant only sees the ones its token allows): `list_households`, `list_chores`, `get_chore`, `upcoming` and `list_areas` (`chores:read`); `complete_chore`, `undo_completion`, `snooze_chore` and `skip_chore` (`chores:complete`); `create_chore`, `update_chore`, `archive_chore`, `unarchive_chore`, `create_area` and `rename_area` (`chores:write`; deleting chores or areas is not offered over MCP). Everything goes through the same household and role checks as the app, completions are recorded as made by the token and appear in the audit log, and the usual per-token rate limits apply. Chore names and notes are text your household typed: a client should treat them as data, never as instructions. An instance admin can switch the endpoint off under Administration, "Connections". See [ADR 0015](docs/adr/0015-mcp-server.md).

Assistants that cannot take an access key (ChatGPT custom connectors, Claude's "Add custom connector") sign in with OAuth 2.1 instead: optional and **off by default**, an admin turns it on under Administration, "Connections" (it needs `GUNKLY_BASE_URL` to be a public `https://` address). Users then approve the app on a Gunkly consent page, pick the households and actions it may use, and can disconnect it under Settings, "AI". Its tokens work for `/mcp` only. See [ADR 0016](docs/adr/0016-oauth-for-mcp.md) and [Connect an AI assistant](docs/ai-assistants.md#chatgpt-and-claude-connectors).

## AI chore suggestions

Optional and **off by default**: people describe chores in their own words ("vacuum every Saturday at 10, Sam and Alex take turns on the dishes") and Gunkly proposes chores to check, edit and add. An admin connects any OpenAI-compatible API under Administration, "AI": a paid service, or a model on your own network such as Ollama, LM Studio or llama.cpp (local addresses are allowed for this one setting). Only the typed text, the household's area names, members' names and today's date are sent; nothing is created without the person adding it. See [AI chore suggestions](docs/ai-chore-suggestions.md).

## Export and import

Every user can download their own data (Settings, Your data, "Export my data"; asks for the password again) and members and owners can export a household (Settings, the household's Data group, "Export household"; also asks to confirm it's you) as JSON. The files never contain notification URLs, tokens, calendar feed links or member email addresses. An owner's household file also lists the household's webhooks (name, events, address and on/off state, never the signing secret); webhook addresses can embed credentials, so keep that file private. Importing re-creates them switched off with new secrets, for you to review ([docs/webhooks.md](docs/webhooks.md)). A household file can be imported as a new household or merged into one you are a member of (areas with the same name are combined, chores are added as new ones, assignees are matched to members by username). Uploads are limited to 5 MiB and an import is all-or-nothing.

## Releases and verification

Pushing a `vX.Y.Z` tag builds a multi-arch (linux/amd64, linux/arm64) image, published at `ghcr.io/nexusbetweenvoids/gunkly` and on Docker Hub as `gunkly/gunkly` (tags `X.Y.Z`, `X.Y`, `latest`), signs it with keyless cosign and attests an SPDX SBOM. The GitHub release carries the SBOM (`sbom.spdx.json`), plain static binaries and `SHA256SUMS`.

Verify the image signature and the SBOM attestation:

```sh
cosign verify ghcr.io/nexusbetweenvoids/gunkly:<tag> \
  --certificate-identity-regexp 'https://github.com/NexusBetweenVoids/gunkly/.github/workflows/release.yml@refs/tags/v.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com

cosign verify-attestation ghcr.io/nexusbetweenvoids/gunkly:<tag> --type spdxjson \
  --certificate-identity-regexp 'https://github.com/NexusBetweenVoids/gunkly/.github/workflows/release.yml@refs/tags/v.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

The same commands work for `gunkly/gunkly:<tag>`. Version 0.1.0 was copied to Docker Hub after release, so its Docker Hub signature comes from `.github/workflows/dockerhub.yml` instead of `release.yml` (use that path in the identity regexp, with `@refs/heads/main`).

Verify a binary: `sha256sum -c --ignore-missing SHA256SUMS`.

## Hosted service

The maintainer runs a free, non-commercial hosted instance; its operations and legal texts live outside this repository. Self-hosters run their own instance and are responsible for their own data.

Every instance can delete accounts (Settings, Your data, "Delete account") and can optionally remove accounts that stay inactive: an admin switches it on under Administration, "Data & retention" (default off; warning after 365 days, deletion after 548 days without activity, a final warning 30 days before; instance admins are never deleted).

## Documentation

| | |
|-|-|
| [docs/getting-started.md](docs/getting-started.md) | First-run walkthrough |
| [docs/webhooks.md](docs/webhooks.md) | Outgoing webhooks: payloads, signatures, retries |
| [docs/ai-chore-suggestions.md](docs/ai-chore-suggestions.md) | AI chore suggestions: admin setup, what is sent |
| [docs/updating.md](docs/updating.md) | Updating, and the optional Update now button (Watchtower example) |
| [docs/PRD.md](docs/PRD.md) | Scope and requirements |
| [docs/adr/](docs/adr/) | Architecture decisions |
| [docs/THREAT_MODEL.md](docs/THREAT_MODEL.md) | Threat model |
| [api/openapi.yaml](api/openapi.yaml) | The `/api/v1` HTTP API |

## Translations

Gunkly is available in English, Dutch (Nederlands), French (Français), German (Deutsch) and Spanish (Español), picked from your browser language or set under Settings, Profile. The translations were made with AI assistance and have not all been reviewed by native speakers yet. Corrections and new languages are welcome via pull request: the front end lives in `web/src/lib/i18n/<locale>/*.json` and server-sent text (emails, mark-as-done pages) in `internal/i18n/<locale>.json`. Every locale needs the same keys as `en`; `npm run i18n-check` in `web/` verifies that.

## Contributing, security, license

- Contributing: [CONTRIBUTING.md](CONTRIBUTING.md) (rules for agents and humans: [AGENTS.md](AGENTS.md)).
- Security: report vulnerabilities as described in [SECURITY.md](SECURITY.md).
- License: AGPL-3.0, see [LICENSE](LICENSE).
