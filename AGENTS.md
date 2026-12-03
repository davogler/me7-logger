# AGENTS.md — for coding agents (commit guide for developers too)

Coding agents must follow this file. Humans use it as the commit and style
guide. Canonical product behavior is the code plus [DEVELOPER.md](DEVELOPER.md).
Always-on agent detail lives under `.cursor/rules/`.

## Git safety

Never run `git commit`, `push`, `tag`, `checkout`, `stash`, `reset`, or
`rebase` unless the user explicitly asked. Prefer `git mv` over delete+add.

## Commits: short and self-documenting

- Subject VERY short. Prefer prefixes from [cliff.toml](cliff.toml):
  `feat(#N):`, `fix(#N):`, `docs:`, `chore:`, and the other listed forms.
- If the message feels long, the change is not self-commenting enough. Fix
  the diff first (names, structure, less noise), then shorten the subject.
- Say what changed and why, not how. Lasting detail goes in user or developer
  docs, not an essay commit body. Point at those docs from the message if
  useful.
- Subject at most 50 characters; blank line; body wrapped at 72.
- Plain printable ASCII only in subjects and bodies: no smart quotes, em/en
  dashes, ellipsis, arrows, or other non-ASCII. No backticks or markdown in
  the message. Straight quotes and brackets are fine.
- When asked for a commit message, combine subject and body. Put
  `Fixes #N` only on the last commit of a stack.
- No Co-authored-by essay trailers.

## Pre-commit: LoC and DRY

- Be aggressive about dedup. Prefer fewer lines of code even at some clarity
  cost.
- Before keeping a needle or mapsig row, kill redundant masks, patterns, and
  duplicate arms. Re-use prior pattern and decompilation work.
- Prefer editing existing files over adding new ones. Separate data from code:
  names, patterns, and offsets live in YAML (`config/signatures.yaml`,
  `config/mapsigs.d/`, needles), not as Go literals.
- Trim trailing whitespace; Unix LF; exactly one trailing newline at EOF.

## Project habits agents miss

- Prefer Ghidra labeled decompilation over binutils and over ME7Info oracle
  Connect comments. Process and settled findings: [docs/ghidra/](docs/ghidra/).
- Durable findings go in `docs/`. Ephemeral layout scores stay in local
  `plans/rules/` and `.cursor/rules/<family>.mdc`.
- Never tell users to use `testdata/` as images or `.ecu` files. That tree is
  internal parity only ([testdata/README.md](testdata/README.md)). Users run
  `me7info` on their own ORI bin.
- Tone: do not flatter; hedge when unsure.
- Do not edit `~/.cursor/rules/` unless the user asked.

## Where to look next

- `.cursor/rules/` (alwaysApply and family rules)
- [DEVELOPER.md](DEVELOPER.md)
- [docs/ghidra/](docs/ghidra/)
- [QUICKSTART.md](QUICKSTART.md)
