# Settled findings (Ghidra-backed)

Protocol and Connect behavior already in this tree. User docs:
[QUICKSTART.md](../../QUICKSTART.md), [DEVELOPER.md](../../DEVELOPER.md)
Logging.

## Diagnostic Session `0x86`

The StartDiagnosticSession dispatcher compares session kinds `#0x81`, `#0x85`,
and `#0x86`. Needle `diag_session_86` in `config/needles.yaml` locates that
CMPB run. When it hits, `me7info generate` writes `Session=0x86` under
`[Communication]`. Stock shapes omit the line (logger uses `0x81`).
`me7logger --session` overrides the file.

ME7Logger 1.20 uses development session `0x86` for `$23` RAM read on ME7.1
`24BCD`-class boxes. Some layouts (for example `07K`) lack the needle and stay
on stock `0x81`.

This is ECU protocol, unlike `--no-echo` (adapter/host). A future higher-rate
baud switch that sends `$10 $86` with a baud parameter is separate from the
stock Session used for `$23`.

## Connect multi-hit tables

`slow_init_table` is non-unique. Layouts such as `25E` embed more than one
row-start. Generate tries each label until `info/connect.Choose` succeeds
instead of refusing when more than one hit exists.

Direct `SLOW-0x11` / `SLOW-0x01`, fast init, and double slowinit (`SLOW-0x00` in
`log/kwp`) are in. Generate may record `DoubleSlowCapable`; it never auto-sets
`Connect=SLOW-0x00`. User how-to: [QUICKSTART.md](../../QUICKSTART.md).
