# Developer

## Workflow

```mermaid
flowchart LR
  subgraph priv[private, never committed]
    src[DAMOS / A2L / OLS / manual XDF]
  end
  subgraph corpus[ecu-corpus submodule]
    bin[images/part/*.bin]
    def[defs/*.json + provenance]
    cats[categories.json]
  end
  subgraph win[Windows only]
    exe[ME7Info.exe]
  end
  bin --> exe -->|.ecu| oracle[testdata/parity/ecu/me7info]
  exe -.->|Ghidra decompile| port[ported finders]
  port --> cfg[config/*.yaml]
  bin --> gen[me7info generate]
  cfg --> gen
  cats -->|make corpus-bump copies| cfg
  def -->|"make -C publish"| packs["IMAGE-DATE.zip, IMAGE-tuner.xdf"]
  cats -->|"make -C publish"| packs
  gen -->|xdf.Model| kit[xdfkit model + XDF writer]
  gen --> out[.ecu + tuner .xdf, --full-xdf, --labels]
  kit --> out
  out --> log[me7logger log] --> csv[CSV]
  out --> par[me7parity]
  oracle --> par
  def --> par
  par -->|misses| cfg
  par -->|definition errors| src
```

Stage new originals under `testdata/parity/incoming/` (gitignored except its README). `me7parity onboard` scores them and prints the score. `--submit` adds an image when every ME7Info row is 100%. `me7parity corpus` lists every parity image and what `--submit` would store. Report columns and corpus status marks are in `docs/parity.md`. The corpus is a full [ecu-corpus](https://github.com/nyetlabs/ecu-corpus) clone when configured, otherwise the `./ecu-corpus` submodule (`CORPUS=` overrides). It does not commit. `make -C publish` writes `build/publish/stage/IMAGE-DATE.zip` from the corpus JSON and `categories.json`, including `IMAGE-tuner.xdf`; `make -C publish upload` rsyncs that directory (`publish/README.md`). Corpus edits, `categories.json` included, are committed and pushed in ecu-corpus, then pulled with `make corpus`; `ecu-corpus/` is a read-only shallow submodule (xdfkit `docs/corpus.md`). ME7Info's `.ecu` output for each image is the only hard 100% oracle.

## Design

`me7info` (`generate`, `probe`, `place`), `me7parity` (the report, plus `onboard` and `corpus`), and `me7logger` (`log`) share one Go module. `me7parity` reads `testdata/parity` and is not in the release. `generate` and `me7logger` locate items in the image as `record.Item` and `record.Map`. The `.ecu` writer reads those. `xdf.Model` converts the maps to an xdfkit model (file offsets, provenance origin `auto`). A cell and each axis take the DAMOS or A2L conversion for that name, role (cells, X, or Y), and storage width when those defs agree (`config/units.yaml`). A `_1_A` name with no sample takes the `_0_A` scale for that role and width. A clock name takes the factor for the image clock from `config/units.yaml`. A name those files do not agree on stays factor 1. xdfkit files the model with `Tuner` or `Categorize` and writes the XDF. `parity` reads the corpus definitions with xdfkit `canon` and `model`. me7-logger imports xdfkit; xdfkit never imports me7-logger.

`me7info place` and `--5120`: [QUICKSTART.md](QUICKSTART.md) / [README.md](README.md).

The generator is a masked byte search plus a few opcodes (selector, case bounds, `EXTP`), not a disassembler. A RAM address located by bytes is a row in `config/signatures.yaml`. A flash body is a row in `config/mapsigs.d/` (`common.yaml` plus the layout block's shards from `config/mapsig-shards.yaml`). Neither name, pattern, nor offset is a literal in Go. A row should match a code layout, not one image; check it across the corpus.

Out of scope: `.kp`, OLS, DAMOS, WinOLS, ecuxplot, `mapdump`. Do not copy NefMoto `Communication/`.

## xdfkit

`go.mod` pins xdfkit; there is no committed `replace`. `make go.work` writes a gitignored `go.work` that uses an optional local xdfkit checkout when that file is missing, so builds and tests can track unreleased xdfkit. Delete the file to build the pin. Before pushing a change that needs new xdfkit code, push xdfkit, then `make xdfkit-bump` (pins its `master` as a pseudo-version) and `make check-pinned` (builds and vets; `make test` runs it), and fold `go.mod` and `go.sum` into the commit. Bump again after xdfkit history is rewritten. Releases should pin a tagged xdfkit; `make package` warns on a pseudo-version.

## Config

Each file in `config/` documents its fields in its header. `units.yaml`, `storage.yaml`, and `sets.yaml` group conversions, cell shapes, and map forms of one Bosch name; tier and axis count stay in `testdata/parity/names/tuner.yaml`. `config/user/*.yaml` overlays them in filename order; a row of the same name replaces the shipped one, and `drop: true` removes a needle. `--user`/`ME7_USER` picks another directory. `config/examples/needles.yaml` is not loaded.

Files load from `config/` beside the executable (symlinks resolved) when present, else the embedded copy. `make build` mirrors `config/` into `build/config/` with `rsync --delete`, leaving `build/config/user/` alone, so edits reach `build/me7info` on the next build. `go run` and `go test` binaries have no `config/` beside them and use the embedded copy. `--core`, `--names`, `--meas`, `--map`, `--alias` (or `ME7_*`) replace one file.

Flags use pflag (`internal/cli`): a long name takes two hyphens (`--user`), its one-letter short name one (`-u`), and `-user` is an error.

`signatures.yaml` and the selected `mapsigs.d/` shards run top to bottom (common first, then the block's list), RAM first, and the first row that hits fills a name. Prepended axis counts become rows and columns only when they account for every byte up to the body; never invent a count of 1. Only named maps reach the XDF.

`config/categories.json` is the corpus `categories.json` (xdfkit `docs/corpus.md`), copied by `make corpus-bump`; a test fails when they differ. It files each XDF map under a category. The tuner XDF holds only its names plus the maps at their axis addresses; `--full-xdf` holds every named map, with the rest under `Other`. `--model` writes that full model as JSON for the corpus (`publish/README.md`). The model checksum is the ME7Sum slot for the image family. ME71 is ME7.1. A family with no row leaves it unset. Corpus `--submit` sets the same field from the bin (`docs/parity.md`).

Cell width is the mapsig `bits`, else `config/storage.yaml`: the majority width, sign, and shape of that name in the corpus DAMOS and A2L defs. Names that share a cell are one row, and a row with parts replaces it for those part numbers (`go test ./config -update`). `unsized` means those defs disagree on shape. A table the locator did not fully size takes that shape unless a count it read disagrees. Which axis is x comes only from the lookup call (`xat`, `yat`, `yord`, the caller's column header, or the header order), never from the counts. An axis not read is `ordinal` when the table says so, else `unknown`.

A constant at a table axis address becomes a 1d axis-point curve with that axis's count and data, so xdfkit links the axis to it. That happens only when every axis there has the same shape, the image values strictly increase, and no other map starts inside the curve. Otherwise it stays a constant. `probe --maps` prints each conflict as `xdf: KEY at 0xADDR: ...`, for an axis point left as a constant, an alignment drop or move, and a shape taken from the image record. The line names the mapsig pattern that stored the map.

### Axes on an interpolator call

The body is R12, or R13 page plus R12 low bits. The column header is the first of: an R13 immediate; R15 page with R14 low bits; a RAM load of R14 or R13; the header immediate stored through R12 before `MOV [ram], R4`. A second header loaded near the call is the row; conflicting or missing rows stay unset for `ytable` to fill. A caller may name an axis-point table with `ytable` (and `rows`) when that header store is unset; the table is a `table: true` mapsig whose address is the pattern hit. A `CALLS` into segment 0 outside the flash image uses the row's own `interp`. ME7.2 map calls into segment 1 are `map_interp_rom` in `config/needles.yaml`: the callee is not in the flash image, and the call frame is the same R12 and page form.

## Logging

Baud, request size, and `SamplesPerSecond`: [README.md](README.md) / [QUICKSTART.md](QUICKSTART.md).

K-line framing and init in `log/kwp` were checked against a ME7Logger 1.20 capture on a corpus `24BCD` (ME7.1 1.8T) box with `Connect=SLOW-0x11`: headerless `[len, SID, …, checksum]` with extended `00 len` when the payload is empty or longer than 63 bytes; drain the 5-baud address echo before the `0x55` sync; wait ISO 9141-2 W5 before the first request after slow init. Headerless TX is confirmed for that layout/slow-init shape, not yet for every layout block or for fast init. TX echo verify (and `--no-echo` for adapters that do not loop) is host/cable handling for any half-duplex K-line session — not Connect or `.ecu`.

Diagnostic `Session` is an ECU property: `me7info` locates the StartDiagnosticSession `0x81`/`0x85`/`0x86` dispatcher (`diag_session_86` in `config/needles.yaml`) and writes `Session=0x86` into `.ecu` when present (ME7Logger uses that for `$23` on `24BCD`). Layouts without the needle (for example some `07K` forms) leave Session unset / stock `0x81`. `me7logger --session` overrides the file. Connect multi-hit `slow_init_table` rows (layout `25E`) are tried until `connect.Assess` / `Choose` succeeds; Ghidra labeled decompilation is authoritative for Connect/Session, not ME7Info oracle `.ecu` comments ([docs/ghidra/](docs/ghidra/)).

Generate never emits `Connect=SLOW-0x00`; it may set `DoubleSlowCapable` when the slow table has KW1281 at `0x01` and KWP at prefer (capability only). Cluster need is vehicle-side — force via `--connect` / `.ecu` edit; logger fallbacks are in [QUICKSTART.md](QUICKSTART.md) Connect. A future higher-rate path that negotiates 56000 baud still needs its own parameterized `$10 $86` with a baud byte; that is separate from the stock Session used for `$23`.

## Parity

Images are in the private [ecu-corpus](https://github.com/nyetlabs/ecu-corpus) submodule (`make corpus`); oracles are in `testdata/parity`, whose files document themselves. `testdata/` is internal parity use only and is deprecated for users; they must run `me7info` on their own ORI bin (see [QUICKSTART.md](QUICKSTART.md)). `XDFKIT_CORPUS` points elsewhere; `XDFKIT_REQUIRE_CORPUS=1` fails on a missing corpus.

`me7parity --data testdata/parity` prints the report from shipped config only. `make test` fails only when an image is below 100% against its legacy `testdata/parity/ecu/me7info/<image>.ecu`; every other score is coverage.

Each image's definition is its corpus model JSON. Fix definitions in the corpus, not here. `provenance.origin` `damos`/`a2l` is the reference, and a different address is a miss. `handmade` or unset is an oracle only: disagreements still hit and are listed under `handmade xdf disagrees`. `detected` is read and left out of both sections. Hits, tiers, and confidence are in `docs/parity.md`.

## Documentation

| Document | Covers |
| --- | --- |
| [AGENTS.md](AGENTS.md) | Coding agents; commit and style guide (LoC, short subjects) |
| [docs/parity.md](docs/parity.md) | `me7parity` report, corpus, and onboard marks |
| [docs/tuner-stages.md](docs/tuner-stages.md) | Tuner tier meanings (D–S) |
| [docs/layout-blocks.md](docs/layout-blocks.md) | Code-layout blocks and finder priority |
| [docs/ghidra/](docs/ghidra/) | Ghidra-backed analysis workflow and settled findings |
| [publish/README.md](publish/README.md) | Definition zip stage and upload |
| [QUICKSTART.md](QUICKSTART.md) | Commands, `session.cfg`, user overrides |

## Version

`git describe` is the version. Commit subjects use the `cliff.toml` prefixes; see [AGENTS.md](AGENTS.md).
