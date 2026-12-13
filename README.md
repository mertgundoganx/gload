<h1 align="center">⚡ gload</h1>

<p align="center">
  <strong>Load testing that answers the real questions.</strong><br>
  How fast is it? How much can it take? Will it survive launch day?
</p>

<p align="center">
  <a href="https://github.com/mertgundoganx/gload/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/mertgundoganx/gload/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://codecov.io/gh/mertgundoganx/gload"><img alt="Coverage" src="https://codecov.io/gh/mertgundoganx/gload/graph/badge.svg"></a>
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="License" src="https://img.shields.io/badge/License-MIT-green">
  <img alt="Protocols" src="https://img.shields.io/badge/protocols-HTTP%20%C2%B7%20WS%20%C2%B7%20GraphQL%20%C2%B7%20gRPC%20%C2%B7%20TCP-7c3aed">
  <img alt="PRs Welcome" src="https://img.shields.io/badge/PRs-welcome-brightgreen">
</p>

<p align="center">
  <a href="https://gload.dev"><b>gload.dev</b></a> ·
  <a href="#-quick-start">Quick start</a> ·
  <a href="#-guides">Guides</a> ·
  <a href="#-reference">Reference</a> ·
  <a href="https://github.com/mertgundoganx/gload/releases">Releases</a>
</p>

<p align="center">
  <img src="docs/terminal.webp" alt="gload CLI running a 5-second load test and printing the results — requests, RPS, error rate, and latency percentiles" width="820">
</p>

gload is a single binary that starts as a one-line load test in your terminal and grows into a full web dashboard: saved services, live charts, result history, multi-step scenarios, scheduled runs and CI checks. No scripts to write, no runtime to install, nothing to sign up for.

## ✨ Why gload

- **🎯 Answers, not just numbers.** *Find Capacity* ramps up until your service saturates and tells you its sustainable requests/second and how many instances you need. *Simulate Launch* replays a traffic spike and returns **READY**, **AT RISK** or **NOT READY**.
- **🖥️ A real web UI, built in.** Dashboard, live charts, history, side-by-side comparisons and printable reports, served from the same binary.
- **🚀 An honest, fast engine.** Sharded, allocation-free metrics (about 55 ns per recorded request) keep the CPU on sending requests. Every number is measured, never estimated.
- **🧩 No-code scenarios.** Chain requests, extract tokens, weight endpoints and generate fake data with `{{gen.email}}`-style placeholders.
- **🔌 More than HTTP.** HTTP/1.1, HTTP/2, WebSocket, GraphQL, gRPC and TCP.
- **🔁 Fits your workflow.** Cron schedules, Slack/Teams/Discord/email alerts, JUnit output, GitHub PR comments, Prometheus metrics and distributed workers.
- **🔒 Safe by default.** Listens on localhost only; exposing it requires a token.

---

## 🚀 Quick start

### 1. Install

<table>
<tr><td><b>Download a binary</b><br><sub>Linux, macOS, Windows</sub></td><td>

```bash
# pick your platform: linux-amd64, linux-arm64, darwin-amd64, darwin-arm64, windows-amd64.exe
curl -fsSL -o gload https://github.com/mertgundoganx/gload/releases/latest/download/gload-darwin-arm64
chmod +x gload
```

</td></tr>
<tr><td><b>Go</b><br><sub>Go 1.27+</sub></td><td>

```bash
go install github.com/mertgundoganx/gload/v2@latest
```

</td></tr>
<tr><td><b>Docker</b><br><sub>linux/amd64, arm64</sub></td><td>

```bash
docker pull ghcr.io/mertgundoganx/gload:latest
```

</td></tr>
<tr><td><b>From source</b></td><td>

```bash
git clone https://github.com/mertgundoganx/gload.git && cd gload && make build
```

</td></tr>
</table>

### 2. Run your first test

```bash
gload -u https://api.example.com/health -c 50 -d 30s
```

A live terminal view shows progress as the test runs. Add `--no-ui` for plain output, for example in CI. Here is a real run against a small local service:

```text
$ gload -u http://localhost:3000/health -c 50 -d 30s --no-ui

  gload - Load Test Results
  ────────────────────────────────────────
  Target:       GET http://localhost:3000/health
  Duration:     30.0s
  Concurrency:  50
  ────────────────────────────────────────
  Requests:     507325
  RPS:          16910.4
  Errors:       0 (0.0%)
  ────────────────────────────────────────
  Avg Latency:  2.9ms
  P50 Latency:  2.5ms
  P95 Latency:  5.3ms
  P99 Latency:  10.8ms
  Min Latency:  2.0ms
  Max Latency:  82.7ms
  ────────────────────────────────────────
  HTTP 200:    507325
```

### 3. Open the dashboard

```bash
gload --web
```

Open **http://localhost:8080**. Add a service (or paste a cURL command, or start from a template) and press **Run**.

With Docker, the container must be reachable from outside, so it needs an access token:

```bash
export GLOAD_TOKEN=$(openssl rand -hex 24)
docker run -p 8080:8080 -e GLOAD_TOKEN -v gload-data:/home/app/.gload ghcr.io/mertgundoganx/gload:latest
```

Then sign in at http://localhost:8080 with the token. See [Security and deployment](#-security-and-deployment) for details.

---

## 🧭 What gload can tell you

| Question | Where to look |
|---|---|
| *How fast is this endpoint right now?* | `gload -u <url>` in the terminal, or **Run** in the web UI |
| *How much traffic can one instance take?* | **Find Capacity**: auto-ramps to the saturation point → [guide](#find-capacity) |
| *Will we survive the launch / the TV ad / going viral?* | **Simulate Launch**: one number in, a verdict out → [guide](#simulate-launch) |
| *How does it behave under a spike, a soak, a stress test?* | Six built-in **load patterns** → [guide](#load-shapes) |
| *Does the whole user journey hold up, not just one URL?* | **Scenarios** with request chaining → [guide](#scenarios-and-test-data) |
| *Did this pull request make it slower?* | **Assertions** + JUnit + PR comments in CI → [guide](#cicd) |
| *Is it getting slower over time?* | **Schedules**, history, trend charts and anomaly alerts |

---

## 📦 Features at a glance

| Area | What you get |
|---|---|
| **Load models** | Fixed concurrency (closed model) · arrival rate (open model) · RPS cap · linear stage ramps · think time · warm-up · adaptive concurrency toward a target P95 · request batching · per-user cookie jar |
| **Answers** | Find Capacity (measured knee, max sustainable RPS, instance sizing) · Simulate Launch (READY / AT RISK / NOT READY) · quick capacity projection · performance insights · trend and anomaly detection |
| **Scenarios** | Multi-step chaining · extractors (body, header, cookie) · weighted steps · `{{gen.*}}` fake data · `{{env.*}}` variables · JSON data sources · form and multipart bodies |
| **Checks** | Pass/fail assertions on RPS, latency percentiles and error rate · per-response validations (status, contains, regex, JSON path) |
| **Insight** | Live per-interval RPS and latency · Min/Avg/P50/P95/P99/Max · status codes · DNS/TCP/TLS/TTFB timing breakdown · TLS certificate details · 429 rate-limit analysis |
| **Protocols** | HTTP/1.1 · HTTP/2 · WebSocket · GraphQL · gRPC · TCP |
| **Workflow** | Web UI · cURL import · templates · test profiles · queue · cron schedules · workspaces · import/export · CSV/JSON/HTML/PDF/JUnit reports |
| **Integrations** | Slack · Teams · Discord · email · webhooks · GitHub PR comments · Prometheus + Grafana · distributed workers |

---

## ⚖️ How it compares

Each of these tools is excellent at what it targets. gload's angle is
*a batteries-included UI plus capacity and launch-day answers*, not raw
minimalism or scripting depth.

| | **gload** | k6 | vegeta | hey | wrk | Locust |
|---|:--:|:--:|:--:|:--:|:--:|:--:|
| Language | Go | Go | Go | Go | C | Python |
| Single binary | ✅ | ✅ | ✅ | ✅ | build | ❌ |
| Built-in web UI | ✅ | exp. | ❌ | ❌ | ❌ | ✅ |
| Live dashboard | ✅ | Grafana¹ | ❌ | ❌ | ❌ | ✅ |
| Result history & compare | ✅ | ❌ | ❌ | ❌ | ❌ | ~ |
| Capacity-knee finder | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Launch/spike verdict | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Protocols beyond HTTP | WS · GraphQL · gRPC · TCP | WS · gRPC | — | — | — | code |
| No-code scenarios | ✅ | JS | — | — | Lua | Python |
| Distributed | ✅ | ✅ | ❌ | ❌ | ❌ | ✅ |
| CI (JUnit / PR comments) | ✅ | ✅ | ~ | ❌ | ❌ | ~ |
| License | MIT | AGPL-3 | MIT | Apache-2 | Apache-2² | MIT |

<sub>¹ via external Grafana dashboards / k6 Cloud. "exp." = k6's built-in web
dashboard, experimental since v0.48 (`K6_WEB_DASHBOARD=true`). ² wrk ships a
modified Apache-2.0 license. This table is a positioning aid: k6 is more
scriptable, wrk is faster at the raw level, and hey/vegeta are deliberately
simple. Pick what fits your job.</sub>

---

## 📚 Guides

- [The command line](#the-command-line)
- [The web UI](#the-web-ui)
- [Load shapes](#load-shapes)
- [Find Capacity and Simulate Launch](#find-capacity-and-simulate-launch)
- [Scenarios and test data](#scenarios-and-test-data)
- [Pass/fail checks](#passfail-checks)
- [Protocols](#protocols)
- [CI/CD](#cicd)
- [Schedules and notifications](#schedules-and-notifications)
- [Distributed testing](#distributed-testing)
- [Monitoring](#monitoring)
- [Security and deployment](#-security-and-deployment)
- [Data, backups and workspaces](#data-backups-and-workspaces)

### The command line

```bash
# Simple GET: 50 users for 30 seconds
gload -u https://api.example.com/health -c 50 -d 30s

# POST JSON with headers, fake data and a 500 req/s cap
gload -u https://api.example.com/users -m POST \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer TOKEN' \
  -b '{"name": "{{gen.name}}", "email": "{{gen.email}}"}' \
  -c 100 -d 60s -r 500

# Headless, for CI
gload -u https://api.example.com/health -c 10 -d 10s --no-ui
```

With `--no-ui`, gload **exits with code 1** when the error rate is above 10% or no request completed, so a CI step fails on its own. All flags are in the [CLI reference](#cli-flags).

### The web UI

```bash
gload --web              # http://localhost:8080
gload --web --port 9000  # another port
```

- **Dashboard**: every service with its latest RPS, latency and error rate, a live progress bar for running tests and a capacity badge once probed.
- **Create a service**: fill in a form, **paste a cURL command** from your browser's DevTools, or start from a template (REST CRUD API, Authentication Flow, Quick Health Check, API Stress Test, File Upload, GraphQL, WebSocket Echo, Realistic User Simulation).
- **Run it your way**: **Run** (saved settings), **Run Profile** (Light/Medium/Heavy presets), **Run Pattern** (Smoke → Soak), **Capacity**, **Simulate Launch**, **Run Distributed**, or add it to the **Queue**.
- **Watch it live**: per-interval RPS and latency charts while it runs.
- **Dig into results**: percentiles, status codes, timing breakdown, TLS details, 429 analysis, assertion and validation outcomes, and a per-second timeline.
- **Look back**: full history with notes, trend charts, comparisons of 2–5 runs, and exports to CSV, JSON, HTML, PDF or JUnit.

Press <kbd>?</kbd> anywhere for [keyboard shortcuts](#keyboard-shortcuts).

### Load shapes

**Closed vs. open model.** By default gload runs a fixed number of virtual users that each send a request, wait for the answer and send the next (`concurrency`). With an **arrival rate**, new requests keep arriving at a set pace even if the server slows down. This is how real traffic behaves during a surge, and it is what *Simulate Launch* uses.

**Stages.** A stage has a `duration` and a `target`. Load moves **linearly** from the previous target to this one, so a stage with the same target holds steady and a short stage to a higher target is a spike. The target is concurrency by default; with `open_model: true` it is an arrival rate in requests/second.

**Built-in patterns**, from lightest to heaviest:

| Pattern | What it does |
|---|---|
| **Smoke Test** | 5 users for a minute: a sanity check before anything heavy. |
| **Steady Load** | Ramps to ~100 and holds 10 min: confirms everyday traffic is fine. |
| **Ramp Up** | 0 → 500 then hold: shows how latency and throughput evolve as load grows. |
| **Spike Test** | Baseline, then sudden spikes to 1000 and back: burst handling and recovery. |
| **Stress Test** | 200 → 500 → 1000 → 2000, holding at each: finds the breaking point. |
| **Soak Test** | Moderate load for 30 min: surfaces memory leaks and slow degradation. |

```bash
# Run a built-in pattern
curl -X POST http://localhost:8080/api/services/1/run-pattern \
  -H 'Content-Type: application/json' -d '{"pattern_name": "Spike Test"}'

# Or your own stages: ramp to 200 users in 30s, hold a minute, ease off
curl -X POST http://localhost:8080/api/services/1/run-pattern \
  -H 'Content-Type: application/json' \
  -d '{"stages": [{"duration": "30s", "target": 200},
                  {"duration": "60s", "target": 200},
                  {"duration": "30s", "target": 0}]}'
```

Add `"open_model": true` to make the targets arrival rates.

**Profiles** save named presets per service (for example Light / Medium / Heavy) and run them by name or index:

```bash
curl -X POST http://localhost:8080/api/services/1/run-profile \
  -H 'Content-Type: application/json' -d '{"name": "Heavy"}'      # or {"profile_index": 2}
```

**Fine-tuning** (service form → expert mode): think time (fixed or random), warm-up seconds excluded from results, pre-opened connections, adaptive concurrency toward a target P95, requests per user loop, HTTP/2, keep-alive, DNS cache and an optional circuit breaker. All fields are listed in the [service reference](#service-fields).

### Find Capacity and Simulate Launch

Two buttons on every service page answer what you actually want to know before going live.

#### Find Capacity

Instead of guessing a concurrency number, **Find Capacity** raises the load one level at a time, measures steady-state throughput and latency at each level, and stops as soon as it finds the **knee**: the point where throughput stops growing and latency starts climbing. It doesn't blindly overload your system; it stops once it has the answer.

> **Saturates at ~8 concurrent · ~380 req/sec.** Beyond ~8 concurrent requests,
> average latency rises from 21 ms to 34 ms while throughput stays flat.

You also get **scaling guidance**: one instance's sustainable throughput (with a 70% headroom figure), an interactive *target RPS → instances needed* calculator, and a capacity badge on the dashboard.

```bash
curl -X POST http://localhost:8080/api/services/1/capacity-probe   # start (runs in the background)
curl http://localhost:8080/api/services/1/capacity-probe           # results, kept across restarts
```

#### Simulate Launch

Rehearse a sudden surge (a prime-time TV ad, a viral post) by entering **one number**: your expected peak requests/second. gload builds an open-model spike that ramps to the peak in about 20 seconds, holds it, then eases off. New arrivals keep coming even if the target slows down, just like a real crowd.

| Verdict | Meaning |
|---|---|
| ✅ **READY** | Held the peak with low errors and stable latency. |
| ⚠️ **AT RISK** | Reached the peak, but errors climbed or latency degraded. Add headroom. |
| ❌ **NOT READY** | Throughput plateaued below the target or errors spiked. It would buckle. |

It catches quiet failures too: a run with **zero errors** is still **NOT READY** if throughput topped out at half the target while requests piled up in queues.

> **Tip:** run Find Capacity first to learn one instance's ceiling, and test the real path (through your CDN and load balancer), not localhost.

### Scenarios and test data

**Request chaining.** A scenario is a list of steps. Each step can pull values out of its response and pass them to the next step:

```json
[
  {
    "name": "Login",
    "url": "https://api.example.com/login",
    "method": "POST",
    "body": "{\"email\": \"{{gen.email}}\", \"password\": \"test123\"}",
    "extractors": [
      {"name": "token",   "source": "body", "path": "data.access_token"},
      {"name": "user_id", "source": "body", "path": "data.id"}
    ]
  },
  {
    "name": "Get profile",
    "url": "https://api.example.com/users/{{user_id}}",
    "method": "GET",
    "headers": {"Authorization": "Bearer {{token}}"},
    "validations": [{"type": "status_code", "value": "200"}]
  }
]
```

| Extractor source | `path` example | Reads |
|---|---|---|
| `body` | `data.token`, `results[0].id` | a JSON field (dot notation) |
| `header` | `Authorization` | a response header |
| `cookie` | `session_id` | a response cookie |

Give steps a `weight` to **spread traffic** across endpoints instead of running them in order: a step with `weight: 70` gets about 70% of requests.

**Fake data.** Use `{{gen.*}}` placeholders in URLs, headers and bodies; every request gets fresh values, for example `{{gen.uuid}}`, `{{gen.email}}`, `{{gen.name}}`, `{{gen.int}}` and `{{gen.timestamp}}`. See the [full list](#fake-data-placeholders).

**Data sources.** Provide a JSON array of rows. Each iteration takes the next row (round-robin), and its fields become placeholders such as `{{user_id}}`:

```json
[{"user_id": "1", "name": "Alice"}, {"user_id": "2", "name": "Bob"}]
```

### Pass/fail checks

**Assertions** decide whether a whole test passes. If any assertion fails, the result is marked `fail`, which is what CI, JUnit and fail-only notifications look at.

```json
[
  {"metric": "p95_latency", "operator": "lt", "value": 500},
  {"metric": "error_rate",  "operator": "lt", "value": 1},
  {"metric": "rps",         "operator": "gt", "value": 100}
]
```

- **Metrics:** `rps`, `avg_latency`, `p95_latency`, `p99_latency`, `min_latency`, `max_latency`, `error_rate`. Latencies are in milliseconds and the error rate is a percentage.
- **Operators:** `gt`, `gte`, `lt`, `lte`, `eq`.

**Validations** check every single response; a response that fails one counts as an error:

| Type | Passes when |
|---|---|
| `status_code` | the status equals `value` |
| `contains` / `not_contains` | the body does / doesn't contain `value` |
| `regex` | the body matches `value` |
| `json_path` | the JSON field at `path` equals `value` |

> **API note:** `steps`, `assertions`, `validations`, `profiles`, `data_source` and `protocol_config` are stored as **JSON-encoded strings**. When you create services through the API, send them as strings (see the [CI example](#cicd)). The web UI does this for you.

### Protocols

Set `protocol` on a service and pass its options in `protocol_config`. HTTP is the default and supports every feature above.

| Protocol | What a request does | `protocol_config` keys |
|---|---|---|
| `http` | A full HTTP/1.1 or HTTP/2 request | — |
| `websocket` | Sends `message` over a pooled connection and (by default) waits for a reply | `url`, `message`, `expect_response`, `timeout` |
| `graphql` | POSTs `query` + `variables`; GraphQL `errors` count as failures | `url`, `query`, `variables`, `timeout`, `header_<Name>` |
| `grpc` | Connection-level check: a TLS (ALPN `h2`) or plaintext HTTP/2 handshake with a SETTINGS exchange. No RPC methods are called | `address`, `tls`, `plaintext`, `timeout` |
| `tcp` | Opens and closes a TCP connection and measures connect latency | `address`, `timeout` |

```json
{
  "protocol": "graphql",
  "protocol_config": "{\"url\": \"https://api.example.com/graphql\", \"query\": \"{ users(limit: 10) { id name } }\", \"header_Authorization\": \"Bearer TOKEN\"}"
}
```

### CI/CD

The quickest gate is the CLI: `--no-ui` exits non-zero when more than 10% of requests fail.

```yaml
- name: Smoke-test the API
  run: ./gload -u http://localhost:3000/api/health -c 50 -d 30s -r 500 --no-ui
```

For **assertions, JUnit reports and PR comments**, run the web server inside the job. On localhost it needs no token:

```yaml
name: Load test
on:
  pull_request:
    branches: [main]

jobs:
  load-test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: '1.27'

      - name: Install gload
        run: go install github.com/mertgundoganx/gload/v2@latest

      - name: Start the service under test
        run: docker compose up -d my-service

      - name: Run the load test
        run: |
          gload --web --port 8080 &
          sleep 1

          ASSERTIONS='[{"metric":"p95_latency","operator":"lt","value":500},{"metric":"error_rate","operator":"lt","value":5}]'
          ID=$(jq -n --arg a "$ASSERTIONS" '{
                name: "CI test", url: "http://localhost:3000/api/health", method: "GET",
                concurrency: 50, duration: "30s", timeout: "5s", assertions: $a }' |
               curl -s -H 'Content-Type: application/json' -d @- http://localhost:8080/api/services |
               jq -r '.id')

          curl -s -X POST http://localhost:8080/api/services/$ID/run
          sleep 35
          curl -s http://localhost:8080/api/services/$ID/junit > results.xml

      - name: Publish results
        if: always()
        uses: dorny/test-reporter@v1
        with:
          name: Load test
          path: results.xml
          reporter: java-junit
```

- **JUnit XML**: `GET /api/services/:id/junit` maps each assertion to a test case.
- **GitHub PR comment**: `POST /api/services/:id/github-comment` posts a results summary. It needs `GITHUB_TOKEN` and `GITHUB_REPOSITORY` (`owner/repo`); the PR number comes from `GLOAD_PR_NUMBER`, or from `GITHUB_REF` inside GitHub Actions.

### Schedules and notifications

**Schedules** use standard 5-field cron syntax (minute, hour, day of month, month, day of week). When both day fields are set, a day matching either one runs, as in classic cron.

```bash
curl -X POST http://localhost:8080/api/schedules \
  -H 'Content-Type: application/json' \
  -d '{"service_id": 1, "cron_expr": "0 6 * * 1-5"}'     # 06:00 on weekdays
```

If a service is still running when its schedule fires, that run is skipped rather than stacked.

**Notifications** are configured in **Settings** and sent after each test:

| Setting | Purpose |
|---|---|
| `notify_on` | `all`, `fail_only` or `none` (unset = off) |
| `slack_webhook_url` · `teams_webhook_url` · `discord_webhook_url` | Formatted messages with status, RPS, latency and error rate |
| `webhook_url` | A POST with the result as JSON |
| `smtp_host` · `smtp_port` · `smtp_username` · `smtp_password` · `email_from` · `email_to` | Email (STARTTLS when offered, implicit TLS on port 465) |

Use **Send test notification** in Settings to check the setup.

### Distributed testing

Spread one test across several machines when a single one isn't enough.

```bash
# On every worker machine (use the same token everywhere)
export GLOAD_WORKER_TOKEN=<shared secret, 16+ chars>
gload --worker --bind 0.0.0.0 --port 8081

# On the controller: the same GLOAD_WORKER_TOKEN, then
curl -X PUT http://localhost:8080/api/settings \
  -H 'Content-Type: application/json' \
  -d '{"worker_urls": "http://worker1:8081,http://worker2:8081"}'
curl -X POST http://localhost:8080/api/services/1/run-distributed
```

gload checks the workers first and splits concurrency and rate limits across the **healthy** ones, so the total matches your settings. Settings → *Distributed Workers* shows each worker as **Healthy**, **Token rejected** or **Unreachable**.

### Monitoring

- **Prometheus**: `GET /metrics` exposes running tests, totals, and the last test's RPS, latency and error rate (all `gload_*` metrics are listed in the [reference](#prometheus-metrics)).
- **Grafana**: `make compose` starts gload, Prometheus and a pre-provisioned Grafana dashboard:

  ```bash
  export GLOAD_TOKEN=$(openssl rand -hex 24)
  export GRAFANA_ADMIN_PASSWORD='choose-a-password'
  make compose        # gload :8080 · Grafana :3000 · Prometheus 127.0.0.1:9090
  ```

- **Profiling**: start with `GLOAD_PPROF=1` to enable `/debug/pprof/*` (behind the token when one is set).

### 🔒 Security and deployment

gload can send a lot of traffic to any URL, so its UI and API are protected by default.

- **Local by default.** `gload --web` and `gload --worker` listen on `127.0.0.1`. Only local `Host` names are accepted, which blocks DNS-rebinding attacks from websites you visit.
- **A token to go remote.** To listen on another address, set `GLOAD_TOKEN` (16+ characters). Without one the server refuses to start:

  ```bash
  export GLOAD_TOKEN=$(openssl rand -hex 24)
  gload --web --bind 0.0.0.0
  ```

  Browsers get a sign-in page and an `HttpOnly`, `SameSite=Strict` session cookie (derived from the token, never the token itself). Scripts send `Authorization: Bearer $GLOAD_TOKEN`. `/health`, `/ready`, `/metrics`, `/login` and static files stay public for load balancers and Prometheus.
- **Always on.** Cross-site requests that change data are rejected, pages carry a strict Content Security Policy, and the UI loads nothing from third parties.
- **HTTPS.** Use `--tls-cert` and `--tls-key`, or put gload behind a TLS-terminating proxy.
- **Docker.** The image listens on `0.0.0.0` (`GLOAD_BIND`) and therefore requires `GLOAD_TOKEN`. It runs as an unprivileged user, and the binary is read-only.

The database is created with owner-only permissions. Secrets such as webhook URLs and SMTP passwords are masked in API responses but not encrypted at rest. All environment variables are in the [reference](#environment-variables). To report a vulnerability, see [SECURITY.md](SECURITY.md).

### Data, backups and workspaces

- **Storage**: everything lives in one SQLite file, `~/.gload/gload.db`, created on first run. Back it up by copying it while gload is stopped.
- **Retention**: set `retention_days` in Settings; older results are purged hourly (or immediately with **Purge old results now**).
- **Move services between instances**:

  ```bash
  curl -s http://localhost:8080/api/services/export > services.json
  curl -X POST http://localhost:8080/api/services/import -H 'Content-Type: application/json' -d @services.json
  ```

- **Export results**: `GET /api/services/:id/results/export?format=csv` (or `json`).
- **Workspaces** keep teams or environments apart. Pick one with `?workspace=<slug>` or the `X-Workspace` header; services without one go to `default`.

  ```bash
  curl -X POST http://localhost:8080/api/workspaces \
    -H 'Content-Type: application/json' \
    -d '{"name": "Production", "slug": "production"}'
  ```

---

## 📖 Reference

### CLI flags

| Flag | Default | Description |
|---|---|---|
| `-u` | (required) | Target URL |
| `-m` | `GET` | HTTP method |
| `-c` | `10` | Concurrent virtual users |
| `-d` | `10s` | Test duration (`10s`, `1m`, `5m`) |
| `-t` | `30s` | Request timeout |
| `-r` | `0` | Requests-per-second cap (`0` = unlimited) |
| `-H` | — | Header, repeatable (`-H 'Key: Value'`) |
| `-b` | — | Request body |
| `--cookies` | `false` | Per-user cookie jar |
| `--no-ui` | `false` | Plain summary instead of the live terminal view |
| `--web` | `false` | Start the web UI |
| `--worker` | `false` | Run as a distributed worker |
| `--port` | `8080` | Port for `--web` / `--worker` |
| `--bind` | `127.0.0.1` | Listen address (env `GLOAD_BIND`); non-loopback requires a token |
| `--tls-cert`, `--tls-key` | — | Serve HTTPS |
| `--workers` | — | Comma-separated worker URLs |
| `--log-level` | `info` | `debug`, `info`, `warn`, `error` |
| `--log-json` | `false` | JSON log output |
| `--version` | — | Print the version and exit |

### Environment variables

| Variable | Purpose |
|---|---|
| `GLOAD_TOKEN` | Access token for the web UI and API. Required when listening off-loopback |
| `GLOAD_BIND` | Default for `--bind` (the Docker image sets `0.0.0.0`) |
| `GLOAD_WORKER_TOKEN` | Shared controller ↔ worker token (defaults to `GLOAD_TOKEN`) |
| `GLOAD_ALLOWED_HOSTS` | Extra host names accepted in token-less mode, e.g. a local proxy |
| `GLOAD_WS_ORIGINS` | Extra origins allowed to open the live WebSocket |
| `GLOAD_PPROF` | `1` enables `/debug/pprof` |
| `GITHUB_TOKEN`, `GITHUB_REPOSITORY`, `GLOAD_PR_NUMBER` | GitHub PR comments |

<a id="service-fields"></a>
<details>
<summary><b>Service fields</b></summary>

| Field | Type | Default | Description |
|---|---|---|---|
| `name` | string | — | Display name |
| `url` | string | — | Target URL |
| `method` | string | `GET` | HTTP method |
| `headers` | object | `{}` | Request headers |
| `body` | string | — | Request body |
| `content_type` | string | `json` | Body encoding: `json`, `form`, `multipart` |
| `concurrency` | int | `10` | Virtual users |
| `duration` | string | `10s` | Test duration |
| `timeout` | string | `30s` | Per-request timeout |
| `arrival_rate` | int | `0` | New arrivals per second (open model; `0` = use concurrency) |
| `think_time_ms` | int | `0` | Pause between requests |
| `think_time_max_ms` | int | `0` | If set, a random pause between `think_time_ms` and this |
| `warmup_seconds` | int | `0` | Seconds excluded from results |
| `warmup_conns` | int | `0` | Connections opened before the test starts |
| `requests_per_iteration` | int | `1` | Requests per user loop |
| `adaptive_concurrency` | bool | `false` | Adjust users to hold `adaptive_target_ms` |
| `adaptive_target_ms` | float | `500` | Target P95 latency for adaptive mode |
| `circuit_breaker` | bool | `false` | After 10 consecutive failures, pause 3 s, then let one probe through |
| `http2` | bool | `true` | Allow HTTP/2 |
| `disable_keep_alive` | bool | `false` | New connection per request |
| `max_idle_conns` | int | `100` | Idle connection pool size |
| `dns_cache` | bool | `false` | Cache DNS lookups during the test |
| `cookie_jar` | bool | `false` | Per-user cookie persistence |
| `protocol` | string | `http` | `http`, `websocket`, `graphql`, `grpc`, `tcp` |
| `protocol_config` | JSON string | — | Protocol options ([see above](#protocols)) |
| `steps` | JSON string | — | Scenario steps |
| `assertions` | JSON string | — | Pass/fail rules |
| `validations` | JSON string | — | Per-response checks |
| `profiles` | JSON string | — | Saved presets |
| `data_source` | JSON string | — | Rows for data-driven tests |
| `tags`, `group_name` | string | — | Organisation and filtering |

</details>

<a id="fake-data-placeholders"></a>
<details>
<summary><b>Fake data placeholders</b></summary>

| Placeholder | Example |
|---|---|
| `{{gen.uuid}}` | `a1b2c3d4-e5f6-4789-abcd-ef0123456789` |
| `{{gen.timestamp}}` | `2026-01-15T10:30:00Z` |
| `{{gen.unix}}` / `{{gen.unix_ms}}` | `1768473000` / `1768473000000` |
| `{{gen.date}}` | `2026-01-15` |
| `{{gen.email}}` | `xkqmwlpz@test.io` |
| `{{gen.name}}` / `{{gen.first_name}}` / `{{gen.last_name}}` | `James Williams` / `Patricia` / `Rodriguez` |
| `{{gen.phone}}` | `+12145553821` |
| `{{gen.int}}` / `{{gen.int100}}` / `{{gen.int1000}}` | 0–9999 / 0–99 / 0–999 |
| `{{gen.float}}` | `482.37` |
| `{{gen.bool}}` | `true` or `false` |
| `{{gen.hex16}}` / `{{gen.hex32}}` | 16 / 32 hex characters |
| `{{gen.alpha8}}` / `{{gen.alpha16}}` / `{{gen.alnum12}}` | random letters / letters and digits |
| `{{gen.ip}}` | `192.168.42.7` |
| `{{gen.useragent}}` | `Mozilla/5.0 (Windows NT 10.0; ...)` |
| `{{gen.word}}` / `{{gen.paragraph}}` | `consectetur` / a short lorem-ipsum sentence |
| `{{gen.color}}` / `{{gen.country}}` / `{{gen.city}}` | `purple` / `US` / `Tokyo` |

</details>

<details>
<summary><b>API reference</b></summary>

When `GLOAD_TOKEN` is set, every `/api/*` call needs `Authorization: Bearer $GLOAD_TOKEN`.

**Services**

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/services` | List services (`?workspace=<slug>`) |
| `POST` | `/api/services` | Create a service |
| `GET` · `PUT` · `DELETE` | `/api/services/:id` | Read, update, delete |
| `POST` | `/api/services/:id/clone` | Clone |
| `POST` | `/api/services/bulk-delete` | Delete several (`{"ids": [...]}`) |
| `GET` | `/api/services/export` | Export all as JSON |
| `POST` | `/api/services/import` | Import from JSON |

**Running tests**

| Method | Path | Description |
|---|---|---|
| `POST` | `/api/services/:id/run` | Start with saved settings |
| `POST` | `/api/services/:id/stop` | Stop |
| `POST` | `/api/services/:id/run-profile` | Run a profile (`name` or `profile_index`) |
| `POST` | `/api/services/:id/run-pattern` | Run a pattern (`pattern_name`) or `stages` (`open_model` optional) |
| `POST` | `/api/services/:id/run-distributed` | Run across workers |
| `POST` · `GET` | `/api/services/:id/capacity-probe` | Start a probe · probe history |
| `DELETE` | `/api/services/:id/capacity-probe/:runId` | Delete a probe run |
| `GET` | `/api/services/:id/stream` | Live metrics (Server-Sent Events) |
| `GET` | `/api/services/:id/ws` | Live metrics (WebSocket) |

**Results and reports**

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/services/:id/results` | Latest result |
| `GET` · `DELETE` | `/api/services/:id/history` | Recent results · clear history |
| `DELETE` | `/api/services/:id/results/:rid` | Delete one result |
| `PUT` | `/api/services/:id/results/:rid/note` | Annotate a result |
| `GET` | `/api/services/:id/results/export?format=csv\|json` | Export results |
| `GET` | `/api/services/:id/report` | HTML report |
| `GET` | `/api/services/:id/pdf` | Printable report |
| `GET` | `/api/services/:id/junit` | JUnit XML |
| `GET` | `/api/services/:id/capacity-report?run=<id>` | Printable capacity report |
| `GET` | `/api/compare-report?ids=5,8` | Compare 2–5 results |
| `GET` | `/api/services/:id/insights` | Automated insights |
| `GET` | `/api/services/:id/capacity` | Quick capacity projection from the last result |
| `POST` | `/api/services/:id/github-comment` | Post to a GitHub PR |

**Queue, schedules, workspaces**

| Method | Path | Description |
|---|---|---|
| `GET` · `POST` | `/api/queue` | List · add a service |
| `POST` | `/api/queue/bulk-add` | Add several |
| `POST` | `/api/queue/reorder` | Reorder (`{"ids": [...]}`) |
| `POST` | `/api/queue/clear` | Clear pending items |
| `DELETE` | `/api/queue/:id` | Remove one |
| `GET` · `POST` | `/api/schedules` | List · create |
| `PUT` · `DELETE` | `/api/schedules/:id` | Enable/disable · delete |
| `GET` · `POST` | `/api/workspaces` | List · create |
| `DELETE` | `/api/workspaces/:id` | Delete |
| `GET` | `/api/workspaces/:id/services` | Services in a workspace |

**Settings and system**

| Method | Path | Description |
|---|---|---|
| `GET` · `PUT` | `/api/settings` | Read · update (key/value map) |
| `POST` | `/api/settings/test-notification` | Send a test notification |
| `POST` | `/api/settings/purge-now` | Apply the retention policy now |
| `GET` | `/api/workers` | Worker status |
| `POST` | `/api/workers/test` | Check a list of worker URLs |
| `GET` | `/api/templates` · `/api/patterns` · `/api/plugins` | Templates, patterns, protocol plugins |
| `GET` | `/api/version` | Version, Go version, platform, whether auth is on |
| `GET` | `/api/ws/events` | Live event broadcast (WebSocket) |
| `GET` | `/health` · `/ready` | Liveness · readiness (checks the database) |
| `GET` | `/metrics` | Prometheus metrics |

</details>

<a id="prometheus-metrics"></a>
<details>
<summary><b>Prometheus metrics</b></summary>

| Metric | Type | Description |
|---|---|---|
| `gload_running_tests` | gauge | Tests running now |
| `gload_total_services` | gauge | Configured services |
| `gload_tests_completed_total` | counter | Completed tests |
| `gload_tests_failed_total` | counter | Tests that failed assertions |
| `gload_requests_total` | counter | Requests across all tests |
| `gload_errors_total` | counter | Errors across all tests |
| `gload_last_rps` | gauge | RPS of the latest test |
| `gload_last_avg_latency_ms` | gauge | Average latency of the latest test |
| `gload_last_p95_latency_ms` | gauge | P95 latency of the latest test |
| `gload_last_error_rate` | gauge | Error rate of the latest test |

</details>

### Keyboard shortcuts

| Where | Keys |
|---|---|
| Terminal | <kbd>q</kbd> stop and quit · <kbd>Ctrl</kbd>+<kbd>C</kbd> quit |
| Web UI, anywhere | <kbd>n</kbd> new service · <kbd>/</kbd> search · <kbd>t</kbd> theme · <kbd>?</kbd> help · <kbd>Esc</kbd> close / back |
| Web UI, go to | <kbd>g</kbd> <kbd>h</kbd> dashboard · <kbd>g</kbd> <kbd>q</kbd> queue · <kbd>g</kbd> <kbd>s</kbd> schedules · <kbd>g</kbd> <kbd>c</kbd> compare · <kbd>g</kbd> <kbd>x</kbd> settings |
| Service page | <kbd>r</kbd> run · <kbd>e</kbd> edit · <kbd>c</kbd> clone · <kbd>d</kbd> delete |
| Running test | <kbd>s</kbd> stop |

---

## 🏗️ How it works

```mermaid
flowchart LR
    A[CLI flags<br>or web API] --> B[Runner<br>virtual users or arrival rate]
    B -->|requests| T[(Your service)]
    B -->|every response| M[Sharded metrics<br>lock-free, ~55 ns]
    M -->|live snapshots| U[Terminal UI<br>web UI via SSE/WebSocket]
    M -->|final result| S[(SQLite)]
    S --> R[Assertions · reports<br>notifications · Prometheus]
```

The runner drives load with a pool of virtual users (closed model) or a paced stream of arrivals (open model), optionally shaped by stages. Each response is recorded into sharded, mostly-atomic counters, so thousands of workers never queue on one lock. Readers merge the shards into live snapshots without slowing recording down. When the test ends, the result is saved, assertions are evaluated and notifications go out.

<details>
<summary><b>Project layout</b></summary>

```
main.go               CLI entry point and mode dispatch
pkg/config/           Shared configuration types
internal/
  runner/             Load engine (closed/open model, stages, scenarios, capacity probe)
  metrics/            Sharded metrics and snapshots
  server/             Web server, API, live streams
  auth/               Bind policy, tokens, CSRF and Host checks
  storage/            SQLite persistence
  scheduler/          Cron scheduling
  plugin/             Protocol plugins (WebSocket, GraphQL, gRPC, TCP)
  faker/              {{gen.*}} data generators
  notifier/           Slack, Teams, Discord, email, webhooks
  worker/             Distributed worker
  ui/                 Terminal UI (Bubble Tea)
  report/ junit/ github/ prom/ logger/
web/                  Embedded HTML, CSS, JS and fonts
monitoring/           Prometheus and Grafana provisioning
```

</details>

---

## 🛠️ Development

You need Go 1.27+; `golangci-lint` and the standalone [Tailwind CSS CLI](https://tailwindcss.com/blog/standalone-cli) are optional.

```bash
make build     # build ./gload
make run       # build and start the web UI
make test      # all tests (make test-v for verbose, make cover for coverage.html)
make lint      # golangci-lint (make vet for go vet)
make css       # rebuild the embedded Tailwind stylesheet after changing classes
make release   # cross-compile for linux, macOS and windows
make help      # every target
```

## 🤝 Contributing

Contributions are welcome! Fork the repo, create a branch, add tests, run `make test && make lint`, and open a pull request **against `development`** (`main` is the release branch). See [CONTRIBUTING.md](CONTRIBUTING.md) for details.

## 📄 License

[MIT](LICENSE): free to use, modify, distribute and sell. Third-party dependencies compiled into the binary keep their own permissive licenses (MIT, BSD-3-Clause, ISC); see [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
