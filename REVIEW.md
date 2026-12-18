# Review instructions

Failure in this repo means leaking WireGuard private keys, PSKs, or tokens (in logs, errors, git, or test output), binding the panel to `0.0.0.0` or `::`, storing device private keys, or bypassing `internal/wg.Interface` (shelling out to `wg`/`ip` or using `ReplacePeers`). That's always Important.

- A claim about behavior needs a file and a line as evidence.
- If a bug is part of a pattern, say so, so every case gets fixed.
- When `internal/wg` or API handlers change, verify threat-model invariants and mock-vs-real isolation.
- Skip lockfiles, generated code, and anything `make check` already checks.
- Style and naming are a Nit. Report five of those at most.
