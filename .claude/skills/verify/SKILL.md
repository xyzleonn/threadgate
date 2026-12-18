---
name: verify
description: Use after changing schleuse code (Go API, web panel, deploy scripts) and before calling the work done or committing - starts the local mock stack, exercises the changed part, tries one case that must fail, and shows the output.
---

# Verify a schleuse change

Everything here runs locally against the mock WireGuard backend. Never touch the real VPS (`ssh schleuse`, `deploy/deploy.sh`): propose those commands and wait, as AGENTS.md says.

## 1. Checks
- `scripts/check.sh` runs the `make check-*` targets for the areas you changed. The Stop hook runs it too.
- Before a commit, run `make check` (or `scripts/check.sh --all`), as AGENTS.md requires.
- Inside Claude Code's sandbox, Go `httptest` tests and dev servers cannot bind local ports. If tests fail with `newLocalListener` / `bind: operation not permitted`, that is the sandbox, not the code: say so, and do not weaken tests.

## 2. Start the stack (fresh clone works)
- `make dev` builds the backend, creates a throwaway account in `.dev/schleuse.db` and starts:
  - API: http://127.0.0.1:8787 (health: `/api/health`)
  - Panel: http://127.0.0.1:5173 (preview config `web` in `VPN/.claude/launch.json`)
- Dev login password: `$SCHLEUSE_DEV_PASSWORD`, default from `scripts/dev.sh`. Only the local `.dev/` database uses it.

## 3. Exercise the change
- API change: call the changed endpoint with `curl -s` and show status and body.
- Panel change: open the panel in the browser pane, go through the changed flow, take a screenshot.
- Deploy script change: run its test (`deploy/test-install.sh`, `deploy/test-blocklist.sh`), never the script against the server.

## 4. Try one thing that must fail
For example an API call without a session (expect 401), invalid input (expect a validation error), or a peer name that already exists. Show that it fails the right way.

## 5. Report
Show the command output or screenshot for steps 3 and 4, and say plainly what you could not verify and why.
