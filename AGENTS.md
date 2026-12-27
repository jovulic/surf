# AGENTS.md

Surf is a self-hosted `x86_64-linux` container image running authentic Chromium sessions behind a single-port Go gateway. The [README](README.md) says what it does.

## Where things live

Each fact lives in one place. Link to it rather than restating it.

- `doc/product/` says what Surf is, who it is for, why, and the commitments it makes. Start at [PRODUCT](doc/product/01_PRODUCT.md).
- `doc/engineering/` says how Surf is built, at a high level. Start at [OVERVIEW](doc/engineering/01_OVERVIEW.md). [SOURCE](doc/engineering/08_SOURCE.md) covers the layout, tooling and how code is written. `doc/engineering/models/` holds [Alloy models](doc/engineering/models/README.md) that verify the design's invariants and state transitions.
- `doc/decisions/` records each choice and why it was made. `doc/deferrals/` records work left for later on purpose.
- `openspec/` holds the detail the documents leave out, as specs, and the changes that build Surf.

The documents are the design Surf is built toward, whether or not it is built yet. They never track progress.

Use the terms [Terms](doc/product/01_PRODUCT.md#terms) and [DOMAIN](doc/engineering/03_DOMAIN.md) define, with the same meaning and capitals.

## Making changes

- A change to behavior or code starts as an OpenSpec change: `/opsx:propose`, then `/opsx:apply`, then `/opsx:archive`. Use `/opsx:explore` to think a problem through first. A change to the documents alone doesn't need one.
- Once you propose a change that makes design choices, review it before apply with the `review-change` skill, as SOURCE's [Change reviews](doc/engineering/08_SOURCE.md#change-reviews) sets out. Skip that review only for a small, mechanical change, and say so in chat. Every change's last task group reviews it again before archive. Bring the findings to the project owner, who decides each one.
- A change that alters or adds to the design updates the documents, and any Alloy model in `doc/engineering/models/` that covers the changed part, in the same change. Run `just model <name>` and inspect `.alloy/<name>/receipt.json` and its solutions to verify the model holds.
- Before editing a document, read the documents' [Maintenance](doc/README.md#maintenance) section. It sets the writing style, the example world and how IDs are used.
- Prefer local file and symbol inspection over external web searches.
- Write code as SOURCE's [Code](doc/engineering/08_SOURCE.md#code) section sets out.
- Work in logical chunks, each one commit a reviewer can read on its own, with `just check` passing. When changing routing, lifecycles or container definitions, also verify behavior with `just test` or `just cit`. `just format` formats the source files.
- Stop after each chunk so a reviewer can review it before the next one starts.
- Commit messages follow SOURCE's [Commits](doc/engineering/08_SOURCE.md#commits).

## Tools

- Every tool comes from the Nix dev shell, which direnv loads on entering the repository, or `nix develop`. A new tool is added to `flake.nix`, not installed globally.
- An agent's shell may not load direnv, so run tools through the dev shell, as in `nix develop -c just check` or `nix develop -c openspec list`.
- The OpenSpec skills and workflows in `.agent/skills/openspec-*/` and `.agent/workflows/opsx-*.md` are generated. Don't edit them. After upgrading OpenSpec, regenerate them with `openspec update`.
