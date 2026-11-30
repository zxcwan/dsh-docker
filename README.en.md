# dsh-docker

[简体中文](README.md) | [English](README.en.md)

Package the [DeepSeek](https://github.com/deepseek-ai/deepseek-harness) (dsh) web UI
as **a Docker image with login authentication in front of it**. dsh itself comes from the
official npm package `@deepseek-ai/dsh`; this repository assembles "dsh + auth gateway"
and carries a set of stability and usability fixes for the gateway.

- Image: `ghcr.io/zxcwan/dsh-docker:latest` (`linux/amd64` + `linux/arm64`)
- Gateway source: `gateway/` in this repo — a fork of [dsh-gateway](https://github.com/myflv/dsh-gateway)
- Changes relative to upstream: [see below](#changes-relative-to-upstream)

> In one line: **`docker compose up -d`, and a dsh web UI that only listens on loopback
> becomes a service you can reach remotely with authentication.**

## Quick links

| Where | Link |
|---|---|
| Container package (all tags, architectures, digests) | [GHCR · dsh-docker](https://github.com/zxcwan/dsh-docker/pkgs/container/dsh-docker) |
| **Changelog / build records** | [Releases](https://github.com/zxcwan/dsh-docker/releases) — one entry per dsh version, listing the commits behind every build |
| CI build logs | [Actions](https://github.com/zxcwan/dsh-docker/actions) |
| Gateway source | [`gateway/`](gateway/) ([changes vs upstream](#changes-relative-to-upstream)) |

**Available version tags**

| Tag | Pull | Notes |
|---|---|---|
| `0.2.2-rc.5` | `docker pull ghcr.io/zxcwan/dsh-docker:0.2.2-rc.5` | Current stable line, `:latest` points here · [Release](https://github.com/zxcwan/dsh-docker/releases/tag/0.2.2-rc.5) |
| `0.2.3-alpha.3` | `docker pull ghcr.io/zxcwan/dsh-docker:0.2.3-alpha.3` | Prerelease (never becomes `:latest`) · [Release](https://github.com/zxcwan/dsh-docker/releases/tag/0.2.3-alpha.3) |
| `0.2.3-alpha.2` | `docker pull ghcr.io/zxcwan/dsh-docker:0.2.3-alpha.2` | Earlier prerelease; image only, no release entry |

> Each version also has `-amd64` / `-arm64` single-architecture tags (the layers under the
> multi-arch index); you normally never pull those directly.

## Quick start

```yaml
# docker-compose.yml
services:
  server:
    image: ghcr.io/zxcwan/dsh-docker:latest
    restart: unless-stopped
    environment:
      AUTH_USER: admin                 # login user (required)
      AUTH_PASSWORD: change-me-please  # login password (required; startup fails without it)
      # TZ: Asia/Shanghai              # optional, container time zone
    ports:
      - 8080:8080    # HTTP: login entry + dsh web
      - 8443:8443    # HTTPS: self-signed certificate, for local/LAN debugging only
    volumes:
      - ./workspace:/root              # workspace, ~/.dsh config and ~/.ssh all live here
```

```sh
docker compose up -d
```

Open `http://<host-ip>:8080/plugins/dsh-gateway-auth/login` and sign in with
`AUTH_USER` / `AUTH_PASSWORD`. After login the gateway attaches dsh's startup token
automatically, so you land in the web UI without pasting a `?token=…` URL by hand.

## Configuration

| Variable | Required | Description |
|---|---|---|
| `AUTH_USER` | ✅ | Login user |
| `AUTH_PASSWORD` | ✅ | Login password (bcrypt-hashed in memory, never written to disk) |
| `TZ` | — | Container time zone, e.g. `Asia/Shanghai` |
| `AUTH_TRUSTED_PROXIES` | — | Reverse-proxy trust list, see [Reverse proxy & HTTPS](#reverse-proxy--https) |

| Item | Value |
|---|---|
| Ports | `8080` (HTTP: login + dsh web), `8443` (self-signed HTTPS) |
| Mount | `/root` — workspace, `~/.dsh` (dsh config), `~/.ssh` |
| Process model | The gateway is PID 1; it supervises the dsh child process and forwards signals |

## Image tags

| Tag | Meaning |
|---|---|
| `latest` | Always the newest **non-alpha** dsh version (the one your compose file uses) |
| `<dsh version>`, e.g. `0.2.2-rc.5` | Image for that dsh version |
| `<dsh version>-amd64` / `-arm64` | Per-platform manifests behind the multi-arch index |

Alpha versions only get a version tag and never move `latest`. A rebuild within the same dsh
version overwrites the tag; older digests stay pullable by digest (see “Upgrade and rollback”).

## Upgrade and rollback

```sh
docker compose pull && docker compose up -d
```

Check exactly which build you are running:

```sh
docker compose ps                                # image tag
docker inspect -f '{{.Config.Image}}' <container>  # full reference, digest included
```

### Rollback

Images are tagged by **dsh version**, so rolling back means switching back to the previous
version tag:

```yaml
services:
  server:
    # normal: image: ghcr.io/zxcwan/dsh-docker:latest
    image: ghcr.io/zxcwan/dsh-docker:0.2.2-rc.5     # step back to the previous version tag
```

```sh
docker compose pull && docker compose up -d
```

- See [available tags](#quick-links) above, or `docker pull ghcr.io/zxcwan/dsh-docker:<version>`
- A pinned version tag is not moved by `pull`; switch back to `:latest` once you are satisfied
- Only *an earlier build of the same dsh version* has no tag of its own (the tag is overwritten);
  that one case needs a digest, and each release records it in its “Build history” table
- **Digest rollback only works for 30 days**: the monthly prune deletes digests no tag references
  any more. For long-term rollback use a version tag (e.g. `0.2.2-rc.5`)

## Viewing the configuration file: `/config`

The “Open configuration file” button in dsh settings launches the **server machine's**
default editor (Linux: `xdg-open`). A container has neither a desktop nor an editor, so it
always fails for remote users. The gateway adds a read-only page instead:

- Path `/config`, behind the same session authentication
- Allow-listed to exactly two files: `profiles/web/cordis.patch.yml` (hand-written layer)
  and `cordis.yml` (generated)
- **Secrets are masked**: `sk-…` keeps only the first four characters; values of
  `apiKey` / `token` / `secret` / `password` keys are masked the same way
- Read-only — editing still happens in the settings UI or directly on the file
- At image build time the settings button is rewired to open this page
  (see [build-time patch](#changes-relative-to-upstream))

## Sign in with a DeepSeek account, or just use an API key?

**Using an API key is recommended**: add a provider in settings (`https://api.deepseek.com`
or any relay), put the environment variable name in `apiKeyEnv`, or type the key directly in
the UI; `DEEPSEEK_API_KEY` also works. **Model access does not depend on account sign-in** —
signing in only affects official account data such as balance, subscription and notifications.

If you really want to sign in, mind the platform limit: DeepSeek's `auth_init` **only accepts
loopback callback origins** (even after relaxing the check inside dsh, the platform answers
`{"code":50005,"msg":"PAYLOAD_SCHEMA_MISMATCH"}`). For remote access there are only two ways:

- **SSH tunnel**: `ssh -L 18010:127.0.0.1:8080 user@nas`, then open `http://127.0.0.1:18010`
  in your browser and sign in. Once done you can close the tunnel — the credentials live on
  the server.
- **Use a browser inside the container** (for example dsh's Playwright sidebar panel) at
  `http://127.0.0.1:3080/?token=…`. Afterwards your own browser sees the signed-in state.

> Bridge networking or host networking changes nothing here: the callback must land on the
> `127.0.0.1` of **the machine running the browser**.

## Reverse proxy & HTTPS

- **8443** uses a self-signed certificate generated in the image (SAN contains only
  `localhost` / `127.0.0.1`) — fine for local or LAN debugging. For anything public put
  nginx / Caddy / Lucky in front of `8080` with a real certificate; the cookie's `Secure`
  flag adapts to the request scheme automatically.
- **Login failure throttling** counts per client IP. By default `X-Forwarded-For` is only
  honoured when the direct peer is on a private/loopback network
  (`127.0.0.0/8`, `::1/128`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`),
  and only the **rightmost untrusted hop** is taken — spoofed headers cannot bypass the lock,
  and nobody can lock out somebody else.
  - Proxy on the same host/LAN: defaults are fine, nothing to configure.
  - Proxy elsewhere, or you want it stricter/looser: override `AUTH_TRUSTED_PROXIES`
    (comma-separated CIDRs/IPs); `off` trusts nobody and counts by TCP `RemoteAddr` only.

> **Package visibility**: this repository's package is **public** — `docker pull` needs
> no login and no token. If access fails, check the image name and your network first
> (see the FAQ).

## How it works

```
browser ──► dsh-gateway (Go, gateway/ in this repo) ──► dsh web (npm @deepseek-ai/dsh)
              │  login / session cookie / CSRF / throttling
              │  reverse proxy + startup-token passthrough + __DSH_BOOT__ injection
              └─ /root volume: workspace, ~/.dsh config, ~/.ssh
```

- **Authentication**: bcrypt verification, HttpOnly + SameSite=Strict session cookie,
  CSRF token, lockout after repeated failures
- **Startup token**: dsh no longer trusts loopback hosts, so an index request without the
  process token returns 401. The gateway captures the tokenised URL from the child's stdout
  and supplies it on login redirect and on the index 401 path
- **Boot manifest injection**: the trust-plugin entry is injected into `__DSH_BOOT__` so the
  dsh frontend knows about the gateway
- **Terminal**: nvm ships in the image (`/opt/nvm`) and is wired into login shells;
  `nvm install <ver> && nvm use <ver>` switches Node temporarily (lost on container recreate)

## Changes relative to upstream

Upstream `dsh-gateway` drops the `release` field when it rewrites the `__DSH_BOOT__` manifest,
so the dsh client identifies itself as `unknown` and then treats the next Host graph carrying
`release` as a version change, pausing live updates. This fork keeps that baseline and adds:

| File | Change |
|---|---|
| `gateway/trust_plugin.go` (+ tests) | Keep `release` (`json.RawMessage` + `omitempty`; older graphs do not gain it) |
| `gateway/auth.go` | Mutex around the failure counter; `AUTH_TRUSTED_PROXIES` + rightmost-untrusted `X-Forwarded-For`; allow `/manifest.webmanifest` |
| `gateway/tls.go` | Add `KeyUsageDigitalSignature` to the self-signed certificate |
| `gateway/proxy.go` | Rewrite `Referer` together with `Origin` (rewriting only `Origin` breaks same-origin checks in plugins behind a proxy → panel polling returns 403) |
| `gateway/config_page.go` (+ tests) | New read-only `/config` page: allow-list + secret masking |
| `scripts/patch-settings-document.mjs` + `Dockerfile` | Build-time patch: the “Open configuration file” button opens `/config`; the build **fails** if the target string is missing instead of shipping silently |
| `scripts/check-node-engine.py` + `Dockerfile` | CI verifies dsh's `engines.node` against the image Node version; `node`/`npm`/`npx` are symlinked into `/usr/local/bin` so an overridden `PATH` cannot break startup |

## Build & release

GitHub Actions ([build.yml](.github/workflows/build.yml)) builds and pushes to GHCR:

| Trigger | Notes |
|---|---|
| push to `main` | Build immediately (a fork needs one click on “I understand my workflows”) |
| `workflow_dispatch` | Manual run, optionally with an explicit dsh version |
| Schedule · 00:17 Beijing time (16:17 UTC) | One check a day, **builds only when a new dsh version exists**. The minute deliberately avoids the top of the hour; note that GitHub schedules in practice start 7–9.5 hours late, so it lands around 07:00–09:30 Beijing |

- **Version resolution**: `scripts/dsh-versions.py` takes the newest version that is both a
  GitHub release and published to npm, ordered by real semver (`0.2.2` > `0.2.2-rc.10` >
  `0.2.2-rc.5`), and prints both “newest (alpha included)” and “newest non-alpha”, the latter
  driving `latest`.
- **Automatic releases**: **one release per dsh version** (the tag is the version number,
  `rc`/`alpha` marked prerelease). A rebuild does not add an entry — it updates that release:
  refresh the digest, append the build to a “Build history” table, and keep **that build's
  commit list** inside a collapsible “Changes per build” section, so entries never pile up and
  no commit list is lost. An unchanged digest (pure re-run) does nothing. Alpha versions get
  releases too.
- **Build guards**: the gateway stage runs `go test ./...`; a dsh `engines.node` mismatch fails
  the build; `node` is re-verified with a minimal system `PATH`.

Local build without GitHub:

```sh
git clone https://github.com/zxcwan/dsh-docker && cd dsh-docker
docker build -t dsh-docker:local --build-arg DSH_VERSION=0.2.2-rc.5 .
```

## Repository layout

```
gateway/            Go auth gateway (main process + proxy + injection + /config)
  static/           login page
  trust-plugin/     the injected trust plugin (client.js)
scripts/            version resolution, Node engines check, build-time patch
Dockerfile          multi-stage: Node base → dsh install → Go build → runtime
docker-compose.yml  sample compose (admin/admin is only a sample — change it)
.github/workflows/  CI: build, tag, create releases
```

## FAQ

- **Pull returns 401 / unauthorized**: the package is public and needs no token. Check,
  in order: (1) the image name (`ghcr.io/zxcwan/dsh-docker` — not `docker.io/...`, and
  don't drop `ghcr.io`); (2) that your network/proxy reaches `ghcr.io`
  (`curl -I https://ghcr.io/v2/`); (3) GHCR's own status
  ([githubstatus](https://www.githubstatus.com/)).
- **Actions do not run / a push does not trigger a build**: a fork needs one click on
  “I understand my workflows, go ahead and enable them” on the Actions page.
- **dsh says there is a new version but the image is old**: the schedule runs once a day
  (queued for 00:17 Beijing) and GitHub starts it 7–9.5 hours late in practice; dispatch
  manually or push to the repo to build now.
- **Certificate warning on 8443**: that certificate is for debugging only — use a reverse
  proxy with a real certificate for public access.
- **Node installed via nvm is gone after a container recreate**: it lives in the container
  layer; reinstall it (or bake it into your own Dockerfile).
- **Container fails to start after changing `PATH` / `node` not found**: the image already
  symlinks `node`/`npm`/`npx` into `/usr/local/bin`, so this should not happen; if you
  replaced `PATH` without `/usr/local/bin`, add it back.
- **Panel keeps loading / 403 in the console**: make sure you run the latest image (the
  `Referer` rewrite fix) together with the matching plugin-side same-origin fix.

## Attribution & licence notice

- [DeepSeek](https://github.com/deepseek-ai/deepseek-harness) — dsh itself, consumed as the
  official npm package
- [dsh-gateway](https://github.com/myflv/dsh-gateway) — original gateway implementation,
  upstream of this fork

> **Licence notice**: the upstream repository ships **no licence file**. Under default
> copyright rules that means all rights reserved, so `gateway/` here and its build artifacts
> are legally an *unauthorised derivative distribution*. This repository therefore also ships
> **no licence**, to avoid granting downstream rights it does not have. Private use is
> unaffected in practice; if you intend to redistribute publicly or use it commercially,
> ask the upstream author for permission first, or rewrite the gateway independently.
