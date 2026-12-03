# Method notes (humans and agents)

Short rules that sit between [workflow.md](workflow.md) and mapsig/YAML work.
Checkout paths for the toolkit stay in local agent rules.

## Tool roles

- **Twin** a call across images when immediates change; same file offset alone is
  not a twin.
- **Pattern count** (`XX` = one wildcard byte) checks how often a needle hits
  before you keep a row.
- A headless **decompile run is read-only**: a function it creates is not kept
  until you save the printed C beside the program.

## Before keeping a mapsig row

- Prefer a **donor** image that already scores the name. Copy that row; wildcard
  only the immediates that changed (typical: words after `E6 Fx`, `F2 Fx`,
  `C2 Fx`, `F3 F8`, `F7 F8`, `F6 F4`, `42 F4`).
- The new pattern must hit **once** on the target and on no image that should
  not store the name. If the row alone is multi-hit, prefix bytes from before
  the donor hit and wildcard those immediates the same way.
- Decompile the donor call and the new site; save both C files **before**
  keeping the row. A twin only chooses the address.

## Pointer and axis fields

- `xat` / `yat` read an **`F2`** operand (axis-point table setup). A **`C2`**
  byte load is not that word.
- A call-frame **tail** that occurs more than once names the wrong site. Prefer
  a unique tail or an `open` window.
- The C166 decompiler can reject a function whose `E6` page immediate becomes
  an offset past `0xffffff`. Save the callees; do not force that window.

## Finders and RAM labels

- Family finders live in the ME7Info decompilation tree as uncompiled `unused/`
  sources (typed harness is separate). Walk that finder in order for the miss.
- A finder that names a measurement (`nmot`, `rl`, `tmot`, …) uses that **RAM
  word**. Take the address from labels (from `generate --labels` / the image
  `.ecu`), then xref or immediate search to the call.

## What not to trust

- ME7Info oracle **Connect** comments are not protocol truth; labeled C is.
- Matching a whole call frame from a finished image onto a new one usually
  fails; widen immediates from a donor row instead.
