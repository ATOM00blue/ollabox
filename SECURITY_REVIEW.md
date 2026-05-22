# Security & Quality Review — ollabox

Date: 2026-05-22
Reviewer: autonomous application-security review (Go 1.25, Bubble Tea TUI)
Scope: full repository at commit `3416ade` (origin/main).

Tooling used:
- `go build ./...`, `go vet ./...`, `gofmt -l .`, `go test ./...`
- `govulncheck ./...` (golang.org/x/vuln v1.3.0)
- `gosec ./...` (default ruleset)

Threat model note: ollabox is a local TUI that talks to an Ollama HTTP server
chosen by the user (`-host` flag / `OLLAMA_HOST`). The server endpoint is
therefore user-controlled rather than attacker-controlled, so this is not a
classic remote SSRF surface. The realistic risks are (a) a **compromised or
malicious Ollama server / man-in-the-middle** sending hostile responses, and
(b) **operator mistakes / surprising input** in the host value. Findings are
prioritised accordingly.

---

## Summary of findings

| ID | Severity | Area | Status |
|----|----------|------|--------|
| H1 | High | Supply chain — 16 Go stdlib advisories | Fixed (toolchain pin + CI) |
| H2 | High | Resource exhaustion — unbounded response bodies | Fixed |
| M1 | Medium | Host handling — no URL scheme allowlist | Fixed |
| M2 | Medium | Goroutine leak + cross-stream chunk race | Fixed |
| M3 | Medium | No per-request timeout on in-app API calls | Fixed |
| L1 | Low | `New()` client has no dial timeout | Fixed |
| L2 | Low | Double JSON unmarshal per stream line | Fixed |
| L3 | Low | CI Go version may not include security patches | Fixed |
| I1 | Info | TLS verification not disabled (good) | No action |
| I2 | Info | No command execution of untrusted input (good) | No action |
| I3 | Info | Model names sent in JSON body, not URL path (good) | No action |

No Critical issues were found. `gosec` reported 0 issues.

---

## High

### H1 — 16 known vulnerabilities in the Go standard library (supply chain)
**Severity:** High
**Where:** toolchain (`go.mod` `go 1.24.2`; CI `go-version: '1.24'`); reachable from
`internal/api/client.go:79,246,252,264` and `cmd/ollabox/main.go:45`.
**Detail:** `govulncheck ./...` against the build toolchain (go1.25.1) reported 16
*reachable* standard-library advisories, including:
- GO-2026-4971 — panic in `net.Dial`/`LookupPort` on NUL byte (Windows).
- GO-2026-4918 — infinite loop in HTTP/2 transport on bad `SETTINGS_MAX_FRAME_SIZE`.
- GO-2026-4870 — unauthenticated TLS 1.3 KeyUpdate DoS.
- GO-2025-4012 — unbounded cookie parsing → memory exhaustion in `net/http`.
- GO-2026-4601 / GO-2025-4010 — IPv6 host literal parsing bugs in `net/url`
  (directly on the `url.JoinPath` / `http.NewRequestWithContext` paths this tool uses).
- plus several `crypto/tls` and `crypto/x509` advisories.
**Impact:** A malicious or MITM'd Ollama endpoint could trigger DoS / memory
exhaustion / panics via the HTTP/TLS stack. These are all fixed by patched Go
releases (the latest needed fix is in go1.25.10).
**Fix applied:** Added a `toolchain go1.25.10` directive to `go.mod` and pinned CI
to a Go version that contains the fixes (`go-version: '1.25.10'`). Re-running
`govulncheck` under go1.25.10 reports **"No vulnerabilities found."** No source
changes were required because the fixes live in the standard library.

### H2 — Unbounded response bodies (memory-exhaustion DoS)
**Severity:** High
**Where:** `internal/api/client.go`
- `do()` line 119: `json.NewDecoder(resp.Body).Decode(out)` — used by
  `Version`, `List`, `PS`, `Show`. No limit on bytes read.
- `Pull()` (line ~209) and `Chat()` (line ~262): `bufio.Scanner` caps a single
  *line* at 1 MiB, but nothing caps the *total* stream length.
**Detail:** A compromised/malicious Ollama server (or an MITM on a plain-HTTP
`-host`) can return an arbitrarily large `/api/tags` body or an unbounded chat /
pull stream. The non-streaming JSON decode will buffer the whole thing; the
streaming readers will run until the process is OOM-killed. The only existing
limit was on `statusError` (`io.LimitReader(resp.Body, 1<<16)`).
**Impact:** Remote-triggered memory exhaustion / denial of service of the client.
**Fix applied:**
- Non-streaming reads now decode through `io.LimitReader` with a generous but
  bounded cap (`maxResponseBytes = 16 MiB`), and reject responses that exceed it.
- Streaming reads (`Chat`, `Pull`) now wrap the body in a byte-counting limited
  reader (`maxStreamBytes = 512 MiB` total) so a never-ending stream is cut off
  with a clear error instead of growing memory without bound. The per-line 1 MiB
  cap is retained.

---

## Medium

### M1 — No URL scheme allowlist on the host value
**Severity:** Medium
**Where:** `internal/api/client.go` `normalizeHost` (lines 50–59) / `New`.
**Detail:** `normalizeHost` adds `http://` only when the value contains no
`://`; any value that already has a scheme is passed through verbatim. So
`-host file:///etc/passwd`, `gopher://…`, `unix://…`, `ftp://…` etc. are accepted
and handed to `http.NewRequestWithContext`. The Ollama API only ever speaks
HTTP(S); other schemes either error confusingly deep in the transport or (for
`file://`) could behave unexpectedly. This is the host-validation hardening
called out in the review brief.
**Impact:** Low real-world exploitability (the user controls the value), but it
is a host-validation gap and a foot-gun. Restricting to `http`/`https` is the
correct hardening.
**Fix applied:** Added `validateHost` which parses the normalised URL, enforces
an `http`/`https` scheme allowlist, and requires a host. `New` now stores the
validation error and every request returns it (wrapped) instead of issuing a
request to an unsupported scheme. A friendly message is shown in the UI.

### M2 — Goroutine leak + cross-stream chunk-delivery race
**Severity:** Medium
**Where:** `internal/ui/commands.go` `waitForChatChunk` / `waitForPullProgress`
(lines 106–110, 126–130); `internal/ui/chat.go`, `internal/ui/models.go`.
**Detail:** The streaming UI uses a "subscription channel" pattern: each received
chunk schedules another `waitForChatChunk` command, which blocks on `<-sub`.
When the stream ends, `chatDoneMsg` arrives and the model stops scheduling new
waits — but the **last** `waitForChatChunk` is already running and blocked on
`<-sub` forever (the final done-chunk has empty content and is never sent).
Result: **one goroutine leaks per chat and per pull** for the life of the
process. Worse, because `chunkSub` / `pullSub` are created once and reused for
every conversation, a leaked reader from a previous chat can steal the **first
chunk of the next chat** — a real correctness race, only partially masked by the
64-slot buffer.
**Impact:** Steadily leaking goroutines over a long session; occasional dropped
first token / progress update on a subsequent stream.
**Fix applied:** `waitForChatChunk` / `waitForPullProgress` now also select on
`ctx.Done()` so the in-flight wait unblocks and exits when the stream's context
is cancelled (which now always happens — see below). They return a sentinel
"stream closed" message that the reducers ignore, so no goroutine remains
blocked. The chat/pull code now always cancels the stream context on completion
(the chat path already cancelled on `chatDoneMsg`; the pull path now cancels on
`pullDoneMsg`), guaranteeing the waiter wakes up. Added regression tests.

### M3 — No timeout on in-app non-streaming API calls
**Severity:** Medium
**Where:** `internal/ui/commands.go` (`checkHealth`, `loadModels`, `loadRunning`,
`deleteModel` all use `context.Background()`); `internal/api/client.go` `New`
builds an `http.Client{Timeout: 0}`.
**Detail:** The default client has no timeout, and the periodic/refresh commands
pass `context.Background()` with no deadline. If a host accepts the TCP
connection but never sends a response (e.g. a black-holed proxy, a wrong port
that happens to be open, or a slow MITM), these calls hang indefinitely. Because
they run as Bubble Tea commands (goroutines), each hung call leaks a goroutine,
and the 3-second ticker keeps spawning new `checkHealth`/`loadRunning`
goroutines that also hang — unbounded growth.
**Impact:** Goroutine accumulation and a permanently "loading" UI against a
non-responsive-but-connectable host.
**Fix applied:** Added `requestTimeout` (15 s) applied via
`context.WithTimeout` inside the non-streaming commands, and a sane dial/idle
timeout on the default client transport in `New`. Streaming commands (chat /
pull) intentionally keep using a cancellable, deadline-free context because a
long generation or a multi-GB model download legitimately takes minutes; they
are bounded by user cancellation (`esc`) and the new total-stream byte cap (H2).

---

## Low / Info

### L1 — Default `New()` client had no dial timeout
Fixed as part of M3: `New` now installs an `http.Transport` with a dial timeout,
TLS handshake timeout, and response-header timeout, while leaving the overall
`Timeout` at 0 so streaming still works (bounded by context + byte caps).

### L2 — Each stream line is JSON-unmarshalled twice
`Pull`/`Chat` unmarshalled every line once for the error envelope and once for
the payload. Tidied to a single decode into a struct that carries both the
payload fields and an `Error` field. Behaviour unchanged; slightly less work per
chunk. (Cosmetic / not security.)

### L3 — CI Go version may miss the security patches
`.github/workflows/ci.yml` used `go-version: '1.24'` with `check-latest: true`,
which resolves to the latest 1.24.x — that does **not** include the 1.25.x fixes
above. Pinned CI to `go-version: '1.25.10'` so CI builds/tests with a patched
toolchain (matching the new `toolchain` directive). The release workflow was
likewise bumped.

### I1 — TLS verification (good)
TLS verification is **not** disabled anywhere; no `InsecureSkipVerify`, no custom
`tls.Config`. HTTPS hosts are verified normally. No action.

### I2 — No execution of untrusted input (good)
No use of `os/exec`, `exec.Command`, shell invocation, or template execution.
Model names and chat content are only ever sent to Ollama as JSON. No action.

### I3 — Model names are sent in the JSON body, not the URL path (good)
`Show`/`Delete`/`Pull`/`Chat` put the model name in the request body
(`{"model": "..."}`), so there is no URL/path-injection surface from model names.
`endpoint()` only ever joins fixed, literal API paths. No action.

### I4 — No secret leakage (good)
No tokens/credentials are read or logged. The host string (which may contain
userinfo if a user supplies it) is shown in the offline banner; this is
user-supplied and local, so acceptable. No action.

---

## Intentionally not changed

- **Streaming calls remain deadline-free (by design).** Chat generation and
  model pulls can legitimately run for many minutes; imposing a wall-clock
  timeout would break documented behaviour. They are instead bounded by explicit
  user cancellation (`esc`) and the new total-byte cap (H2).
- **Plain HTTP to `127.0.0.1` is allowed (by design).** This is Ollama's default
  and the documented behaviour; we do not force HTTPS for loopback.
- **`go.mod` `go` directive kept at 1.24** (lowest supported language version, as
  advertised in the README "Requires Go 1.24+"), with a separate
  `toolchain go1.25.10` directive so builds use a patched compiler/stdlib without
  raising the minimum language requirement for `go install` users on 1.24.x —
  note `go install` will auto-download the toolchain. See H1/L3.

---

## Verification (post-fix)

- `go build ./...` — clean
- `go vet ./...` — clean
- `gofmt -l .` — clean (no files listed)
- `go test ./...` — all pass (race detector run in CI on Linux/macOS; local
  Windows runner lacks a C compiler for `-race`)
- `govulncheck ./...` (go1.25.10) — **No vulnerabilities found**
- `gosec ./...` — 0 issues
- Smoke: `go run ./cmd/ollabox -host http://127.0.0.1:1` prints the friendly
  "Ollama doesn't seem to be running" banner and continues.
