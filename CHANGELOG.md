# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Internal

- Removed the trailing third-party note from `LICENSE` so GitHub recognises
  it as MIT; the notices remain in `THIRD_PARTY_LICENSES.md`, linked from the
  README.

## [2.0.0] - 2026-12-13

### Upgrading from 1.x

- `gload --web` and `gload --worker` now listen on `127.0.0.1`. To reach them
  from other machines, set a token and bind explicitly:
  `GLOAD_TOKEN=$(openssl rand -hex 24) gload --web --bind 0.0.0.0`.
- Docker: the image listens on `0.0.0.0` and refuses to start without
  `GLOAD_TOKEN` (`docker run -e GLOAD_TOKEN=... -p 8080:8080 ...`). The
  `latest` tag moves to 2.0.0; use the `1.1.0` tag to stay on 1.x.
- `docker compose`: set `GLOAD_TOKEN` and `GRAFANA_ADMIN_PASSWORD`;
  Prometheus is now published on loopback only.
- Distributed testing: use the same `GLOAD_WORKER_TOKEN` (or `GLOAD_TOKEN`) on
  the controller and every worker, and start workers with `--bind 0.0.0.0`.
- Scripts calling the API of a token-protected server must send
  `Authorization: Bearer $GLOAD_TOKEN`.
- The circuit breaker is off by default; enable it per service if you relied
  on it.
- Go users: the module path is now `github.com/mertgundoganx/gload/v2`.

### Security

- **The web UI and worker now listen on `127.0.0.1` by default** (previously
  all interfaces, with no authentication). A new `--bind` flag (or `GLOAD_BIND`)
  selects the address.
- **Token authentication.** Listening on anything other than loopback requires
  `GLOAD_TOKEN` (at least 16 characters); without it the server refuses to
  start. The browser UI gets a sign-in page and an `HttpOnly`,
  `SameSite=Strict` session cookie derived from the token (never the token
  itself), plus a sign-out button; API clients send
  `Authorization: Bearer <token>`. `/health`, `/ready`, `/metrics`, `/login`
  and static assets stay public, and unauthenticated `/health` only reports a
  status.
- **Workers require a token** off-loopback (`GLOAD_WORKER_TOKEN`, falling back
  to `GLOAD_TOKEN`); the controller sends it on every call. Previously any
  host that could reach a worker could make it send traffic anywhere. Workers
  also validate the received configuration and ignore web/worker mode flags.
- Cross-site request forgery: state-changing requests from other origins are
  rejected in every mode.
- DNS rebinding: in token-less (loopback) mode only local `Host` names are
  accepted (extend with `GLOAD_ALLOWED_HOSTS`).
- Fixed several XSS paths in the web UI where service, step, extractor and
  profile values were inserted unescaped, including into inline event
  handlers. Service and step HTTP methods are now validated server-side.
- Added a strict Content Security Policy and `Cross-Origin-Resource-Policy`,
  `Permissions-Policy` and (over TLS) HSTS headers. The live-metrics stream
  no longer sends `Access-Control-Allow-Origin: *`.
- Fonts are self-hosted: the UI no longer loads anything from Google Fonts.
- Optional HTTPS: `--tls-cert` / `--tls-key`.
- Webhook (Slack, Teams, Discord, generic) URLs, which contain secrets, are
  no longer written to logs when delivery fails.
- Email notifications: header injection through CR/LF in subjects and
  addresses is prevented; SMTP connections time out, use STARTTLS when the
  server offers it (or implicit TLS on port 465), and only authenticate when
  the server supports it.
- The SQLite database and its directory are created owner-only (`0600` /
  `0700`), including the WAL and shared-memory files.
- `docker compose`: Prometheus is published on loopback only, and Grafana no
  longer has a default admin password (`GRAFANA_ADMIN_PASSWORD` is required).
- Built with Go 1.27.5. The previous Go 1.26.2 toolchain carried 32 standard
  library vulnerabilities reachable from gload's code (`net`, `net/http`,
  `crypto/tls` and others, per `govulncheck`); `govulncheck` now reports none.
- Release binaries and the Docker image are built with `-trimpath`, so local
  build paths no longer end up in the binary; the published image now carries
  an SBOM and max-mode build provenance.

### Added

- Circuit-breaker toggle in the service form (expert mode) and a
  `circuit_breaker` service field.
- Distributed runs report which workers started and which were unavailable;
  worker status shows **Token rejected** separately from **Unreachable**.

### Changed

- **Breaking:** the server binds to `127.0.0.1` unless `--bind` is given, and
  any other address requires `GLOAD_TOKEN`. The Docker image sets
  `GLOAD_BIND=0.0.0.0`, so containers must be started with `GLOAD_TOKEN`
  (`docker compose` also requires `GRAFANA_ADMIN_PASSWORD`).
- **Breaking:** the circuit breaker is now opt-in (off by default). It
  previously stopped sending after 10 consecutive errors in every test, which
  hid the real error rate of a failing target. When enabled, its half-open
  state now lets exactly one probe request through.
- Distributed runs split concurrency and rate limits across healthy workers
  only, with the remainder spread so the totals match the service's settings
  (previously unhealthy workers still took a share).
- Invalid test configurations (zero or negative durations, out-of-range
  concurrency or rates, unknown protocols, protocol setup errors) are now
  rejected up front with a 400 instead of running a broken test. An unknown
  protocol no longer silently falls back to HTTP.
- CLI `--no-ui` runs now exit non-zero when no request completed.
- Live metrics are pushed 4 times a second (previously 10), and the dashboard
  sends downsampled sparklines; charts look the same with far less traffic.
- Performance:
  - Faster metrics hot path: per-shard latency totals and no per-request clock
    reads (about 35–40% less time per recorded request under contention,
    still allocation-free).
  - Arrival-rate mode reuses virtual-user state instead of allocating it per
    arrival; regular expressions in validations are compiled once.
  - The HTTP connection pool is sized to the test's peak concurrency.
  - The DNS cache honours timeouts and cancellation, shares one lookup between
    concurrent connections, and no longer doubles connect time on failure.
  - Dynamic-data placeholders (`{{gen.*}}`) are about 3x faster with 4x less
    memory.
  - Response bodies past the validation size cap are drained so keep-alive
    connections are reused.
  - Static assets are served with ETags (304 revalidation); gzip is skipped for
    already-compressed files, and live updates are broadcast to clients in
    parallel so one slow client cannot stall the others.
  - Dashboard and queue polling no longer overlap requests, and live charts
    redraw at most once per frame (not at all in background tabs).
  - SQLite uses WAL with `synchronous=NORMAL` and a busy timeout.
- The Go module path is now `github.com/mertgundoganx/gload/v2`, as Go
  requires for v2 releases: install with
  `go install github.com/mertgundoganx/gload/v2@latest`.
- Minimum Go version for building from source is now 1.27.
- Migrated the terminal UI to Bubble Tea v2 and Lip Gloss v2
  (`charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`); the v1 modules are
  deprecated upstream. No visible change.
- Updated all Go dependencies to their latest versions (notably
  `modernc.org/sqlite` v1.64.0 and `github.com/coder/websocket` v1.8.16).
- Docker image: `alpine:3.25` runtime on a `golang:1.27-alpine` builder; the
  binary is stripped (smaller image) and reports the real release version
  instead of the in-source default. The binary is now root-owned and read-only
  to the unprivileged `app` user.
- `docker compose` stack: Prometheus v3.17.0 and Grafana 13.4.0.

### Fixed

- Queued and scheduled runs could overwrite a test already running for the
  same service, leaving it impossible to stop. A queued run now waits for the
  current one, and a scheduled run is skipped while one is in progress.
- Capacity probes leaked their worker goroutines after finishing.
- In arrival-rate mode, arrivals dropped because no virtual user was free were
  silently lost; they now count as failed requests.
- Requests-per-second included the warm-up period, under-reporting throughput,
  and a result's duration kept growing after the test ended.
- Percentiles are now the mean of the samples in their histogram bucket
  rather than the bucket midpoint, so they are no longer biased upwards.
- Coordinated-omission correction (with an RPS limit) now follows the
  standard expected-interval method; it previously measured client idle time
  and could inflate latencies.
- The rate limiter no longer bursts up to a full second of requests after a
  stall.
- Cron schedules: day-of-month and day-of-week are combined with OR when both
  are set (standard cron), `5/15` means "from 5, every 15", Feb 29 schedules
  resolve, and expressions that can never match are rejected. A slow run no
  longer makes the scheduler fire the same schedule twice, and schedule times
  are stored consistently in UTC.
- Server shutdown now waits for running tests to save their results; the
  queue could also stall when an item was added just as it drained.
- gRPC health checks now actually verify an HTTP/2 server (previously any TCP
  listener passed); GraphQL rejects invalid `variables` JSON; WebSocket tests
  reuse one connection per virtual user instead of reconnecting for every
  message.
- Deleting a service at the moment a test starts could leave a run for a
  deleted service; bulk delete now reports services it skipped because they
  were running.
- Keyboard shortcuts fired twice (a leftover handler ran alongside the current
  one), and Escape left confirmation dialogs unresolved.
- Navigating quickly between pages could render a previous page's data over
  the current one.
- The settings page could save default values over the real settings if they
  failed to load; it now shows an error instead.
- Worker health in Settings always showed "Unreachable".
- The UI now returns to the sign-in page when a session expires, the bulk
  export download is no longer cancelled in some browsers, and an unsupported
  Notification API no longer breaks navigation after a test.
- The terminal UI stops polling once a test has finished.

### Internal

- Security, metrics, runner, plugin, notifier, auth and worker test suites
  extended (CSRF, DNS rebinding, login flow, circuit breaker, capacity-probe
  leak, cron edge cases, distributed load split, and more).
- `golangci-lint` now also enforces `gofmt`; the code base is formatted.
- CI: every GitHub Action bumped to its latest release and pinned to a full
  commit SHA; `actions/checkout` no longer persists the token; Go is resolved
  with `check-latest`; golangci-lint v2.16.0.
- Added Dependabot (Go modules, Actions, Dockerfile, compose), with grouped
  weekly PRs into `development`.
- `make licenses` now classifies each license from its text instead of a
  hand-kept list (several modules were mislabelled MIT), and works with
  macOS `sed`; regenerated `THIRD_PARTY_LICENSES.md`.
- `make build`/`make release` strip and trim binaries; `make docker` stamps the
  version; `make clean` removes the right coverage file.
- Trimmed the Docker build context via `.dockerignore`.
- Corrected the "How it compares" table (hey and wrk licenses; k6's
  experimental built-in dashboard) and linked gload.dev under the README badges.
- Replaced the README hero screenshot with an animated terminal demo of the
  gload CLI (`docs/terminal.webp`).
- README rewritten: a question-driven overview, a 3-step quick start
  (binary, `go install`, Docker), task-focused guides, a Security section,
  and the long reference tables (API, service fields, placeholders, metrics)
  in collapsible sections. API examples now send scenario, assertion and
  protocol fields as JSON strings, as the API expects.

## [1.1.0] - 2026-07-12

### Added

- **Clear history** — a service page button that deletes all of a service's
  test results and capacity-probe runs, resetting it to its freshly-created
  state while keeping its configuration.

### Fixed

- The dashboard and queue now list **every** concurrently running test, not
  just one. Running several tests at once previously surfaced only the first.

### Internal

- Added a "How it compares" table to the README (positioning against k6,
  vegeta, hey, wrk, and Locust).
- Added a dashboard screenshot to the top of the README.

## [1.0.2] - 2026-07-12

### Security

- Fixed a DOM-based XSS where a crafted URL hash (e.g.
  `#/services/<markup>`) could inject markup through the client-side router.
  Service ids parsed from the route are now coerced to numbers before use.
- Bounded the rate-limiter's channel buffer so an extreme requests-per-second
  value can no longer trigger an oversized allocation.

### Internal

- Bumped GitHub Actions to their Node 24 runtimes (`golangci-lint-action` v9,
  `docker/*` v4–v7) to clear the Node 20 deprecation warnings.
- Added a unit test covering the rate-limiter buffer clamp.

## [1.0.1] - 2026-07-12

### Changed

- Migrated the WebSocket library from the deprecated `nhooyr.io/websocket` to
  its maintained successor `github.com/coder/websocket` (drop-in, no behavior
  change).

### Internal

- Replaced numeric HTTP status literals with `http.StatusMethodNotAllowed` and
  removed an unused interface (staticcheck cleanups).
- Added a `.golangci.yml` config and made the codebase pass `golangci-lint`
  cleanly: intentionally-ignored errors are now explicit (`_ =`) and
  stylistic-only checks are quieted.
- Wired `golangci-lint` into GitHub Actions CI as a dedicated `lint` job.

## [1.0.0] - 2026-07-12

First public release. gload is a high-performance HTTP load tester with a full
web UI — from a one-line CLI test to answering "can my system survive launch day?"

### Engine

- Sharded metrics core: per-request recording in ~56 ns with zero allocations,
  so CPU goes into requests instead of lock contention; snapshots never contend
  with recording.
- Memory-efficient latency histogram (constant ~500 KB regardless of duration).
- Lock-free circuit breaker hot path (mutex taken only on state transitions).
- Configurable concurrency, duration, and timeout.
- Rate limiting (RPS cap).
- **Staged ramping** — smooth linear interpolation between stages, in
  closed-model concurrency **or** open-model arrival rate (req/sec), with an
  in-flight cap to bound a thundering herd.
- Think time / pacing (fixed and random delays).
- Request chaining with response value extraction (JSONPath, headers, cookies).
- Request weights for weighted random endpoint selection.
- Response body validation (contains, regex, json_path, status_code).
- Dynamic data sources with round-robin templating.
- Faker data generation (25+ types: UUID, email, name, phone, etc.).
- Environment-variable support in URLs, headers, and body.
- Cookie/session persistence per virtual user.
- HTTP/2 support with multiplexing.
- Connection-pool controls (keep-alive, max idle, DNS cache) and connection warm-up.
- Adaptive concurrency (auto-scale based on P95 latency).
- Request batching (multiple requests per worker iteration).
- Warm-up period (exclude initial seconds from results).
- Coordinated-omission correction.
- Per-request timing breakdown (DNS, TCP, TLS, TTFB, Transfer).
- Multipart/form-data upload support.

### Capacity & Launch

- **Find Capacity** — an adaptive probe that ramps load level by level, detects
  the saturation knee, and reports max sustainable RPS with scaling guidance and
  an interactive "target RPS → instances" calculator. Results persist, are
  shareable as a print-ready report, and show as a badge on dashboard cards.
- **Simulate Launch** — a one-input (peak req/sec) open-model traffic spike for
  rehearsing a launch surge, followed by a **Launch Readiness** verdict
  (READY / AT RISK / NOT READY).
- **Custom ramp builder** — define your own multi-stage ramp (concurrency or
  arrival rate) directly in the UI.

### Protocols

- HTTP/1.1 & HTTP/2 (default)
- WebSocket (message send/receive)
- GraphQL (query/mutation with error detection)
- gRPC (H2+TLS connectivity)
- TCP (raw connectivity)
- Plugin system for custom protocols

### Web UI

- Service management (create, edit, delete, clone) with a tabbed form
  (Request, Load, Checks, Advanced, Steps).
- cURL import from browser DevTools.
- Test templates (8 predefined: REST CRUD, Auth Flow, Health Check, etc.).
- Real-time metrics streaming (SSE + WebSocket) with live RPS and latency charts.
- Test history with sortable columns, pagination, and per-result deletion.
- Test comparison (side-by-side with color-coded deltas).
- Trend analysis and anomaly detection (2-sigma deviation alerts).
- AI-powered insights (pattern checks) and capacity-planning projections.
- Rate-limiting analysis (429 detection and charting).
- SSL/TLS details (protocol, cipher, certificate info) and timing breakdown.
- Drag-and-drop service reordering; bulk operations (multi-select delete/queue/export).
- Dark/light theme, keyboard shortcuts, unsaved-changes warning, search/filter.
- Mobile responsive with hamburger menu; onboarding guide for new users.
- Real-time collaboration (WebSocket broadcast).

### Load Patterns

- Six lifecycle-ordered built-ins: **Smoke → Steady → Ramp Up → Spike → Stress → Soak**.
- Test profiles (Light, Medium, Heavy presets).

### Assertions & Reporting

- Pass/fail assertions (RPS, latency percentiles, error rate).
- Print-ready HTML reports with SVG charts, including per-second timeline charts.
- Comparative reports (2–5 results side-by-side).
- PDF export, JUnit XML for CI/CD, CSV/JSON result export, and shareable result URLs.

### Notifications

- Webhook, Slack, Microsoft Teams, Discord, and Email (SMTP).
- Configurable triggers (all tests, fail only, disabled).

### Scheduling & Queue

- Cron-based scheduling (5-field expressions).
- Test queue (sequential execution) with bulk queue operations.

### CLI & Infrastructure

- CLI mode with a terminal UI (Bubbletea).
- SQLite persistent storage for services, results, and settings.
- Docker multi-stage build and Docker Compose with a Prometheus + Grafana stack.
- Prometheus metrics endpoint (`/metrics`), health/readiness endpoints
  (`/health`, `/ready`), and opt-in pprof profiling (`/debug/pprof`).
- Graceful shutdown on SIGINT/SIGTERM with partial-summary output.
- Structured logging with JSON mode and configurable levels.
- GitHub Actions CI (race detector + coverage) and GitHub PR-comment integration.
- Distributed testing (coordinator + worker nodes).
- Multi-tenancy with workspaces; data-retention policy (auto-purge old results).
- Import/export services as JSON.

[Unreleased]: https://github.com/mertgundoganx/gload/compare/v2.0.0...HEAD
[2.0.0]: https://github.com/mertgundoganx/gload/compare/v1.1.0...v2.0.0
[1.1.0]: https://github.com/mertgundoganx/gload/compare/v1.0.2...v1.1.0
[1.0.2]: https://github.com/mertgundoganx/gload/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/mertgundoganx/gload/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/mertgundoganx/gload/releases/tag/v1.0.0
