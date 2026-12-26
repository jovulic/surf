# Models

Formal [Alloy](https://alloytools.org/) specifications that check Surf's domain invariants, state transitions and isolation rules. Run a model with `just model <name>`, which writes its receipt and solutions to `.alloy/<name>/`.

| Model | Covers | Verifies |
| --- | --- | --- |
| [`sessions.als`](sessions.als) | [SESSIONS](../12_SESSIONS.md) — Session lifecycles, pinning, shared clients, ephemeral cleanup and exclusive Profile binding | C-03, C-04, C-05, C-06, J-01, J-02, J-03, J-05, EP-02 |

Transitions in `sessions.als` are intentionally atomic. Intermediate concurrency guards (`starting`, `terminating` and `deleting`) are verified by Go `-race` tests.
