# me7parity

`me7parity` reads `testdata/parity` and is not in the me7info release. `NAME` is a prefix of the stem. `8D0907551H-0003` is that image. `8D0` matches every stem that starts with it. A `.bin` suffix is ignored. Corpus path and publish flow: [DEVELOPER.md](../DEVELOPER.md). Tuner tiers: [tuner-stages.md](tuner-stages.md). Layout blocks: [layout-blocks.md](layout-blocks.md). Connect/Session authority: [ghidra/](ghidra/).

Do not ship or recommend `testdata/` contents to end users. The tree (oracle `.ecu` files included) is internal parity tooling only and is deprecated for logging or as sample definitions. Measurement rows are the hard oracle; Connect comments are not. Users run `me7info generate` on their own ORI bin.

## Report

Each score is hits/total and a percent. No arguments: every image. `me7parity report NAME` limits the report, lists misses under open and block, and lists xdfkit lint findings (rule, id, message). A finding is not applied.

`ecu me7info` is the only hard mark: 100% means every row of that image's legacy ME7Info file matched. A file under 256 rows does not set that score. An image with no file, or only a short file, is still listed. Its score is how many `benchmark` names in `names/memory.yaml` sit at one address. That list is the legacy floor plus the critical extras. The tier is D, C, B for stages 1, 2, 3. A is a full hit on the benchmark list. `-` means that stage is open.

| Column | Meaning |
| --- | --- |
| vs ecu-specific | matched rows / rows in the file; `(+N)` is catalog names located here that the file does not name |
| tier | on `ecu me7info`, after the ecu-specific percent. D, C, B, A. D is stage 1, C adds stage 2, B adds stage 3. A is every benchmark name. `-` means D is open. Blank when `names/memory.yaml` is absent. A name at one address counts, including a second row there. A second address does not |
| vs corpus | catalog names located on this image / the full catalog |
| extras | measurement-list names located on this image |
| names | hits in `names/tuner.yaml` |
| tier | on `names`. Highest complete map tier, D through S+; `-` means D is open; `*` means below S (except DAMOS/A2L) |
| axis | axes present on maps that hit / axes those maps list (scalar adds nothing) |
| confidence | bodies that hold up / names that hit |
| block | hits in the other names file for this layout block (blank when none) |
| xdf damos / xdf handmade | maps (and axes) in that definition found at the same address (axes also need count and width) |

### A names hit

- One address. A second address is a miss.
- A curve or map also needs an axis read from the image. On a staged definition an ordinal axis counts and an unknown one does not.
- On a DAMOS or A2L definition, a name that definition contains has to sit on one of its rows.
- A curve or map hits only when each listed axis is set, and when its cell and each image axis have a unit or an agreed conversion.
- `config/sets.yaml` groups forms of one map. An `any` set is one name (one form located, or every form absent). A `both` set is the plain name, or every later form when the plain name is absent.
- A tier is complete when every name hits or is listed in `names/absent.yaml` (generate miss alone is not evidence; see that file's header). Keys under `absent:` that start with `.` are YAML anchors only; `also:` appends shared lists onto blocks.

### Confidence

- Two-axis name: needs row and column count; an image axis must be monotonic. All-zero axis is soft (`all zeros`). Other non-monotonic → hard fail `axis NAME`. Unreadable body → hard fail `body NAME`.
- Missing axis on a listed 2-axis map (`shape`) stays soft when the body is readable.
- Under 16 cells holds up. Larger bodies hold up when each peer in `datasets.yaml` is within two cells or 3%, or when the staged definition is verified.
- More than one cell of zeros holds up only when every peer that has zeros is all zeros. Names in `confidence.yaml` are omitted.

### Named-row extras

open and block are the names that did not hit. `absent` is listed for this layout block (counts toward the grade). `met by <form>` means that family slot is already filled. A tuner name at another address still hits in names and is listed under "handmade xdf disagrees".

## Corpus

`me7parity corpus` lists every parity image and what `--submit` would store. `--submit` writes `defs/<stem>.json`, sets that row's `def` column, and does not commit, push, or upload. Columns: status, tier, delta, confidence.

`--grades` prints name, stage, confidence, and source for the download page (no submit). `--staged` reads each zip's definition instead of locating maps again.

- Stage: D→1, C→2, B→3-, A→3, S→3+; open D is `-`.
- Source (xdfkit `docs/model.md`): `verified` (`provenance.verified`); `DAMOS` (origin `damos`/`a2l`); `handmade`; `matched` (detected whose `reference` agrees outside `except`); `detected` otherwise.
- Confidence gate: high bodies must be more than half the tuner names that scored; a zero denominator fails. xdfkit does not read tiers.
- Under a named row: handmade, open, and block (same marks as the report). Non-parity definitions with placeholder keys are listed with tier `-` and confidence `-`.

### What `--submit` writes

- Stamp digests cover the document without `stamp` (`stamp.tool` alone does not change the file). An identical row is still stored when digests differ (`forced`); origin stays.
- Stored objects keep previous conversion and units on the body and on axes that already existed. Handmade and detected take the locator shape, storage, and axis addresses. New axes take the locator scale. Corpus defs keep min/max from `units.yaml` (and ApplyScales propagates them); only undocumented full raw spans (e.g. 2^20-wide) are omitted. Wrong handmade scales are fixed in the handmade def. A raw value (factor 1, no offset, no units) takes the agreed DAMOS/A2L conversion for that name, role, and width (`config/units.yaml`). Clock names take the image clock factor. `_1_A` with no sample takes `_0_A` for that role and width.
- Description becomes the name table; comment becomes the locating needle. Low body confidence appends a short phrase after the needle. Missing axes add `missing x axis` / `missing y axis`. Expected but missing scales add `no scale` / `no x scale` / `no y scale` (codewords, config bytes, and error classes never get a scale note).
- Detected packs apply agreed scales before those notes. A non-empty ESKONF comment replaces the stored one. Other handmade comments stay. DAMOS and A2L keep conversion, units, and layout. A units.yaml radix is still written, and precision with it, when that display differs.
- Replacing a handmade file records it as `reference` (`except` from `config/sets.yaml`). `verified` and an existing `reference` carry over on detected regenerate.
- The ME7Sum slot is `checksum` (`module`, `slot`, `index`) from the bin's family. ME71 is ME7.1 and uses ME7VAG. A family with no row leaves it unset.

### status

| Mark | Meaning |
| --- | --- |
| `eligible` | stored; origin becomes `detected` |
| `identical` | same names; description, comment, and layout would stay |
| `forced` | names match; stamp digests of the merged model differ; origin stays |
| `verified` | `provenance.verified`; existing objects stay; missing located names added (`verified, +N`) |
| `origin damos` / `origin a2l` | conversion, units, and layout stay. A units.yaml radix that differs is written (`display N`). An open map grade or confidence 0/0 does not hold it |
| `origin unset` | no provenance origin; left in place |
| `handmade short NAME` | that handmade name was not located; other deltas may still write; origin stays `handmade` |
| `handmade disagrees NAME` | more than one located address; partial write keeps `handmade` |
| `grade -` | name grade below D; `handmade` scores without waiting for a grade |
| `confidence N/M` | high bodies half or fewer |
| `axis NAME` | axis turns and is not all zeros |
| `body NAME` | body unreadable |
| `keys` | blank-id keys `obj-N`; `--submit` clears them |
| `lint DS01` / `lint DS03` | would-be definition has that finding; row left in place. Other lint codes print only (`autocorrect.md` in xdfkit) |
| `def unreadable` | definition file could not be read |

### delta

| Mark | Meaning |
| --- | --- |
| `+N` | names added (`eligible`) |
| `~N` | descriptions, comments, addresses, or layouts brought in line |
| `~N +N` | both, while a short name remains; origin stays `handmade` |
| `layout N` | detected file held back; `--submit` writes only located layouts onto raw objects |
| `key N` | placeholder keys cleared |
| `force` | stamp digests differ; `--submit` writes the merged model |

`eligible` is a full cover: every current name at the same address and at least one new name, or an empty definition that passed the grade. A matching name set whose description or comment would change is also eligible (`~N`). Both `KFPED_0_A` and `KFPED_1_A` cover a handmade `KFPED` (same for `KFPEDR`); one variant does not, and a located `KFPED` does not cover a handmade `KFPED_0_A`.

## Onboard

`me7parity onboard` lists corpus images not yet in `images.yaml`. It runs ME7Info when no `.ecu` is present. Columns are name, family, score, and add. Score is the legacy file when that file is a full export, and how many benchmark names sit at one address when it is short or missing. `add` is `yes` when `--submit` would write the image. A score, a missing `.ecu`, a missing layout id, a shared layout, or a missing block does not leave the name out. An unreadable bin stays off the list. The oracle and the `layouts.yaml` id are written when the file is a full score and the id is new. Each new id is commented with that image's part number. A golden that already had an `.ecu` and drops under 100% restores the files. A new row with no file, or a short file, does not.

Flash path: `<corpus>/images/<part>/NAME.bin` (`<part>` is the part number, with a trailing letter index removed); stem must be a row of `<corpus>/corpus.tsv`. Filesystem paths are rejected. `--corpus` is `XDFKIT_CORPUS`, else `./ecu-corpus`. Set `ME7INFO_EXE` to your [ME7Info.exe](https://github.com/nyetwurk/ME7L); `WINE` defaults to `wine`. An existing `.ecu` is left in place.

Columns: name, family, score, add. Family is the romsys name (`ME7.2`, `ME7.4.4`, `ME7.8`) or the Bosch ident family (`ME7.1`, `ME7.5`). `-` when neither is present.

- score: rows of a full legacy file, or the benchmark name count when the file is short or missing. `-` when the image was not scored.
- add `yes`: `--submit` writes the name. An unreadable bin is `no`.
