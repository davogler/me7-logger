# Ghidra-backed analysis

Mapsig, Connect, and diagnostic Session work in this repo is checked against
**labeled decompilation**, not against ME7Info oracle Connect comments or
disassembly from binutils.

## Why

- ME7Info `.ecu` files under `testdata/` are measurement oracles. Their
  Connect lines and comments are not ground truth for protocol fields.
- A saved C function (stem, address, Bosch name, finder) plus stem notes let
  the next developer avoid re-probing the same call.
- Pattern/twin tools choose a candidate address; the decompile confirms the
  body and name before a mapsig or needle row is kept.

## Artifacts

| Artifact | Role |
| --- | --- |
| `me7info generate --labels` TSV | RAM and map labels imported into the Ghidra program before closing a map |
| Saved decompilation (one address per file) | Authoritative read of that function; do not re-decompile the same address |
| Stem notes | `function` / `rejected` / `donor` lines that would otherwise be re-probed |

User-facing Session and Connect behavior: [QUICKSTART.md](../../QUICKSTART.md),
[DEVELOPER.md](../../DEVELOPER.md) Logging. Settled protocol findings:
[findings.md](findings.md). Process: [workflow.md](workflow.md). Method
(donor wildcards, tool roles, finders): [method.md](method.md). Agent and
commit guide: [AGENTS.md](../../AGENTS.md).

## Local tooling layout

Checkout paths for the ME7 Ghidra toolkit, headless project tree, and CLI
wrappers are **not** documented here. They live in local agent rules and
`plans/` for developers who keep those trees beside this repo. This directory
describes durable process and findings only.

Ephemeral layout progress (latest score, next finder) stays in local
`plans/rules/` and family cursor rules. Only closed, reusable findings belong
under `docs/ghidra/`.
