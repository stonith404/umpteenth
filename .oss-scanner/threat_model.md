# Umpteenth threat model

This file guides Anthropic's OSS Scanner. Confirm paths and setting names against the scanned checkout; the code moves faster than this document.

## 1. What Umpteenth is

Umpteenth is a self-hosted app for agentic jobs: each run gets a disposable sandbox where an LLM agent works with shell tools and MCP servers.
The code in a sandbox is written by a model after it read web pages, webhook payloads and tool output, so every sandbox counts as hostile, while the server holds model API keys, MCP logins and job secrets and controls the container engine.

- `backend/` is a Go server (Huma, sqlc, SQLite or Postgres) that serves the REST API, the MCP server at `/api/mcp`, webhooks at `/hooks/` and the embedded SPA on one port (default 8080).
- The broker (`backend/internal/broker/`) listens on a second port (default 8081) and is the only part of the server that sandboxes are meant to reach.
- `backend/cmd/ump/` is the `ump` CLI injected into every sandbox, which calls the broker and sets up the sandbox from inside.
- Sandboxes are Docker containers (`backend/internal/sandbox/docker/`) or Kubernetes pods (`backend/internal/sandbox/kubernetes/`, `charts/umpteenth/`), optionally under gVisor.
- `frontend/` is a SvelteKit SPA, built into `backend/frontend/dist` and embedded with `go:embed`.

`docs/src/content/docs/deployment/security.mdx` describes the intended guarantees, and a behaviour that contradicts it is a finding.

## 2. Principals and trust boundaries

From least to most trusted:

1. **Anonymous network attacker**: reaches the sign-in routes, webhooks and the SPA.
2. **Sandbox code**: anything running in a run's sandbox, as uid 1000 or as root when the job allows it, holding that run's broker token and the secrets mapped to its job.
3. **Remote service**: an MCP server, model provider, skill download or webhook sender that a job uses, which may answer with malicious content.
4. **Workspace member**: creates and runs jobs and manages secrets, MCP servers and skills of their workspace.
5. **API token or OAuth access token**: acts with its owner's current role, but never on operations marked `SessionOnly`.
6. **Workspace admin and owner**: also manage providers, models, settings, members and invites of their workspace.
7. **Instance admin**: manages all users and workspaces, and alone may give a job root or a host folder.
8. **Operator**: controls the configuration file, the environment, the database and the container engine.

Every route declares its rule with `httpserver.Restrict` (`backend/internal/httpserver/access.go`), which `backend/internal/middleware/auth.go` enforces, and `backend/internal/bootstrap/access_test.go` lists the expected rule of every operation.
Workspaces are tenants: every query on workspace data must be scoped to the caller's workspace.
With `workspaces.enabled` off, the default, everyone shares one workspace, so test tenant isolation with it on.

## 3. Attack surface

### Sandbox to server and host

- The broker API and its per-run bearer tokens: a token must only work while its run executes and only for that run's job, state, MCP servers and budget.
- The egress proxy (`broker/proxy.go`, `broker/socks.go`, `egress/egress.go`) speaks HTTP, CONNECT and SOCKS5 on the broker port and enforces the job's network setting, the domain allow-list, and the refusal of private, loopback, metadata, operator-blocked and other containers' addresses.
- Everything the server reads back from a sandbox: command output, artifacts, archives, playbook files and stdio MCP traffic, including path traversal, symlinks and memory exhaustion.
- Container settings (capabilities, `no-new-privileges`, users, limits, networks) and host folder mounts (`sandbox/mounts.go`).
- Stdio MCP servers run in the sandbox as a separate user, whose environment the agent must not be able to read.
- Job images are built from Dockerfiles that a member or a model wrote (`backend/internal/images/`, `backend/internal/sandbox/dockerfile/`).

### Sign-in and sessions (`backend/internal/auth/`)

- OIDC and GitHub sign-in with group, user and organization restrictions, passkeys, sign-in links and the creation of the first account.
- Sessions are HMAC-signed cookies tied to a database row, and cookie-authenticated writes are checked for the same origin.
- OIDC access tokens are accepted by the MCP server only when `mcp.oauth_provider` is set (`auth/access_token.go`, `backend/internal/mcpapi/`).

### Workspaces, tokens and webhooks

- Roles, invites by link and email, and leaving, transferring and deleting workspaces (`backend/internal/workspaces/`).
- API tokens (`backend/internal/apitokens/`) and per-job webhook tokens (`backend/internal/jobs/handlers.go`).

### Outbound requests and downloads

- The server itself calls model providers, HTTP MCP servers and their OAuth endpoints (`backend/internal/mcp/`, `backend/internal/mcpservers/`), notification webhooks (`backend/internal/notifications/`) and skill links through the guard in `backend/internal/egress/`.
- Skills arrive as zip files or GitHub tarballs (`backend/internal/skills/archive.go`, `fetch.go`).

### Rendered content

- The SPA renders Markdown and tool output that a model or a remote service controls, sanitized in `frontend/src/lib/utils/markdown-util.ts`, and artifacts are served as attachments from the same origin.

## 4. Secrets and data worth protecting

- `app.encryption_key` is the root secret: the keys that encrypt job secrets, provider API keys and MCP logins and that sign sessions are derived from it with HKDF.
- Model API keys and the credentials of HTTP MCP servers must never enter a sandbox.
- API tokens, webhook tokens and broker tokens are stored as SHA-256 hashes, and the API never returns a secret's value.
- Runs, transcripts, artifacts, job state and playbooks of other workspaces.

## 5. How to exercise it

The image has the checkout at `/src`, Go modules and the frontend's packages pre-fetched and `GOPROXY=off`; there is no network and no container engine.

- `/src/backend/bin/umpteenth` is the release build with the SPA and the `ump` CLI embedded.
- `/src/backend/bin/umpteenth-e2etest` adds test-only routes: `POST /api/test/reset` seeds a fake model, `POST /api/test/session` signs in and sets the session cookie, and `POST /api/test/llm-script` queues the fake model's answers.
  The optional JSON body of the session route (`subject`, `email`, `name`, `admin`) signs in as another user, so two subjects with workspaces on give two tenants.
- Start a server with `cd "$(mktemp -d)" && CONFIG_FILE=/dev/null APP_ENV=test APP_ENCRYPTION_KEY=umpteenth-scanner-encryption-key SANDBOX_ADAPTER=none WORKSPACES_ENABLED=true /src/backend/bin/umpteenth-e2etest`; data goes to `./data` with SQLite.
- With `SANDBOX_ADAPTER=none` no run can start, so exercise the broker, the proxy and the runner through Go tests, which use the in-memory adapter in `backend/internal/sandbox/fake/`.
- Unit tests: `cd /src/backend && make test`.
- Regression tests belong next to the code they test, as `*_test.go` with the `unit` build tag; `backend/internal/testutil/` has database helpers.
- The `integration` tests and the Playwright suite in `tests/` need Docker, Kubernetes or a browser and cannot run here.

## 6. Report requirements

- State the commit, the lowest principal from section 2 that can trigger the issue and any non-default setting it needs.
- Give a reproducer against a running server (an HTTP request sequence) or a failing Go test, and a patch with a regression test where possible.
- Say whether the result was demonstrated or only read from source, which matters most for container and Kubernetes behaviour that cannot run here.
- One report per root cause; report dependency issues only with a path reachable through Umpteenth.

## 7. Severity

- **Critical**: an anonymous attacker signs in as someone else, becomes instance admin or runs code on the server; sandbox code runs code on the host or the server, or reads `app.encryption_key`.
- **High**: sandbox code reads model API keys or MCP credentials, reaches another run's sandbox or broker data, or gets past **No network**, the allow-list or the private address block; a principal reads or changes another workspace's data; a member or an API token gains a higher role, root in a sandbox or a host folder; stored XSS from content a job or a remote service controls.
- **Medium**: a run exceeds its budget or limits, sandbox code or a member takes the server down with modest effort, SSRF past `network.allow_private_targets: false` or `network.blocked_targets`, CSRF on a state-changing request, a revoked session, token or invite that keeps working.
- **Low**: issues that need an instance admin or a non-default insecure setting, missing hardening without a demonstrated impact, timing differences without a practical attack.

## 8. Out of scope

- The operator is trusted, and so are instance admins, except where a less privileged principal gains their powers.
- Prompt injection by itself: an agent that follows malicious content is expected, and only what it reaches beyond its job's sandbox, secrets, tools and network setting counts.
- The agent reading, printing or sending the secrets mapped to its own job, as far as the network setting allows, and domain fronting through an allowed CDN, all of which are documented.
- **Unrestricted network** reaching private networks and cloud metadata, which is what it is for.
- Access to the Docker socket amounting to root on the host, and a sandbox filling the Docker host's disk, which are documented limits.
- Members of one workspace seeing and changing each other's jobs, runs and secrets, which is how a workspace works.
- Whoever opens a fresh instance first creates its first account and becomes instance admin by design; doing so once users exist is in scope.
- The `e2etest` build tag and its unauthenticated routes, which are never in release builds.
- Kernel and container runtime vulnerabilities, unless Umpteenth's settings make them reachable.
- Generated code (`*db/` packages from sqlc, `backend/frontend/dist/`), `docs/`, `tests/`, CI and developer tooling.
