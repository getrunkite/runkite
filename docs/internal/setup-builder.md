# Browser-only setup builder

The [v0.12.2 publication record](release-verification-v0122.md) lists the
image indexes for newly generated projects. Existing ZIPs retain their
original pins. The December 19 checks below apply to v0.12.0.

## What a first run should prove

A visitor can change a graph and investigate a real run without handing us
a credential or an application. The [setup page](../../site/setup/index.html)
creates a small editable project in memory. The visitor runs the project with
Docker Compose on a trusted machine. This keeps both static websites usable
without a hosted execution service, account database or browser access to a
local Docker socket.

The first example uses a deterministic echo. The diagram connects the Admin
instructions, control plane registration and runner source to the exact files.
A fixed topology keeps the two supported combinations easy to understand.
Credentials, arbitrary graph uploads, hosted runs and production deployment
are outside this first step. Use the [installation guide](../../site/support/install.html#starter)
for the handoff to real local Admin.

## December 19 delivery checks

We generated the two ZIPs at both the root and the Pages project path.
The files matched byte for byte across mounts. Both projects ran on Linux
arm64 against the [published image indexes](release-verification-v0120.md).
The Python starter on host port 2026 and TypeScript starter on 12027
reached readiness, opened the expected Admin route and returned the echo.
Both plane containers listened on 2026. Local browser checks covered
desktop, mobile and navigation without JavaScript. Verify live downloads
again after promotion.

## Decisions and failure modes

- [Project generation](../../site/setup/project.mjs) owns the ID, host port,
  graph registration, Compose file, example, verification program and README.
  [The page](../../site/setup/setup.mjs) renders those same strings as text.
  Invalid settings disable the download and remove the link. Validate again
  when constructing a project. Browser-blocked HTTP ports can pass a Docker
  check while making Admin unreachable.
- [The ZIP writer](../../site/setup/archive.mjs) stores five short UTF-8 files
  under a single validated folder with fixed timestamps. No archive library or
  network call is required. Keep it limited to these small generated inputs.
  Use a maintained general-purpose implementation if the inputs become large
  or user supplied. The browser can request a save but cannot prove completion.
- Use matching v0.12.2 multi-platform image indexes pinned by SHA-256.
  Switch the readiness probe and the plane image together. Existing ZIPs
  keep their original pins. Download a new project or follow the
  [Compose upgrade steps](../deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane)
  when porting edits. The agent directory mounts read-only into both
  containers. TypeScript lives
  under the runner package so imports resolve through its installed modules.
  Mounting over the package would obscure those dependencies. Registry access
  is needed for uncached images even when the static website is available.
- Only the plane HTTP port is published, on IPv4 loopback. The runner uses
  the Compose network for gRPC and HTTP. The demo uses unauthenticated dev
  mode with disposable SQLite. Removing the plane loses history. Never use it
  for sensitive inputs. If extraction or file sharing prevents reads, check
  the directory traversal and file read permissions for both containers.
- Plane readiness alone cannot confirm dispatch. The included check submits
  a fresh message to `/runs/wait`, expects a successful run with a nonempty
  ID and checks the final AI reply. Every attempt creates a run. For a changed
  graph, adapt the check or inspect the new behavior in Admin.

## Local qualification

Chromium 159 saved both files from the builder. Tests covered a 1440 px desktop
viewport and a 375 px touch viewport, keyboard runtime selection, file switching,
clipboard success and manual fallback, invalid inputs, reset, a JavaScript-off
installation link and no extra network requests during generation. After
extraction, Docker Compose on Linux arm64 started both projects separately.
The readiness probe and Admin HTML responded, and the included commands each
returned `Echo: Hello, Runkite!`. Each stack was removed after testing.

| Runtime | Agent and host port | Observed local run ID |
| --- | --- | --- |
| Python / LangGraph | `echo_agent` on 2026 | `ca891273-f044-438e-9c6f-99ca890e920b` |
| TypeScript / LangGraph.js | `demo_ts` on 12027 | `b2b321ee-b856-46e9-bb1f-8c85ef3fc1e2` |

These are local observations. They do not establish physical mobile support,
all browser and host combinations, external model behavior or a production
deployment.

## When changing the builder or updating the pinned release

1. Check the three image indexes against the published release. Update the
   version, digests and affected commands together. Keep the compatibility
   checks tied to the generated files.
2. Run `make test-site`. [The regression suite](../../tests/site_setup_test.mjs)
   reads each ZIP with Python’s independent ZIP reader, checks exact file
   contents, pin formats, bindings and invalid options. It does not start Docker.
3. Save both archives from the browser. Extract each in a fresh directory,
   check `docker compose config` and run the enclosed README steps. Check
   the real reply, local Admin and teardown. Record the platform and run IDs.
4. Use the [website release procedure](../site-hosting.md). Check both the
   root and `/runkite/` mount with relative links and working module MIME
   types. Compare the saved ZIP hashes for identical settings across the
   candidate, GitHub Pages and Cloudflare. Treat live acceptance separately
   from source CI. A website change alone needs no application release.
