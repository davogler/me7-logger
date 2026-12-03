# Ghidra workflow

Process for closing a map, Connect row, or Session needle. Tool install paths
are local; see [README.md](README.md).

## Before a mapsig or byte probe

1. Ensure the image is in the headless Ghidra project (init if missing).
2. Import labels from `me7info generate --labels` for that stem (or rebuild
   the TSV if a measurement the finder needs is missing).
3. Only then probe bytes, twin a call, or decompile to close a name.

## Decompile once

- Run the decompile for an address that has no saved C yet.
- Save the printed C beside the program. The first comment line names stem,
  address, Bosch name, and finder.
- Read that file. Do not fill gaps with objdump or a second decompile of the
  same address.
- Decompile the donor function the same way when widening a row from a
  sibling image.

A byte twin or pattern hit only chooses the address. It does not replace the
decompile.

## Stem notes

Keep short lines that would otherwise be re-probed:

| Kind | Content |
| --- | --- |
| `function` | address, Bosch name, finder, body; wrong window says what it calls instead |
| `rejected` | name, donor stem, call address, why dropped (no pattern bytes) |
| `donor` | name, donor stem, body, call address once decompiled; drop when the row is stored |

Read saved C and notes before another probe.

## Prefer labeled C

When Connect, Session, or a map body is in question, labeled decompilation
wins over ME7Info oracle comments. A generate-vs-oracle Connect difference is
a hint at most.

## Leave durable exports

Save decompilation and notes so the next developer does not re-open the same
window. Config changes (needles, mapsigs) stay in this repo; the C and notes
stay with the Ghidra project tree.

Donor wildcards, twin vs pattern count, and finder/RAM-label tips:
[method.md](method.md).
