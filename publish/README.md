# Publishing map definitions

`me7parity corpus --submit` updates the corpus JSON. `make` in this directory, or `make -C publish` from the repo root, runs `me7publish stage` and writes one zip per definition into `build/publish/stage/`. `make upload` is the public rsync of that directory. The converter is a local xdfkit build when present, otherwise `xdfkit` on `PATH`.

Each corpus definition (`defs/IMAGE.json`, a `corpus.tsv` row whose `def` is set) is one zip, `IMAGE-DATE.zip`. `index.php` is the directory page: it reads the zips in the directory, counts the maps in each definition, and gives each image its own columns for the ECU, engine, code, year, gearbox, and market. The page stays grouped by vehicle, and the column headers sort within each group. The ECU column is the corpus family. The other columns are `vehicles.yaml`, joined into `vehicles.json` beside the page at stage time. Source is always the definition's provenance: `verified`, `DAMOS`, `matched`, `handmade`, or `detected` (`docs/parity.md`). Includes images me7info cannot score. Stage is the locate tuner tier for images in the parity set: 1, 2, 3-, 3, then 3+ (open D is `-`). Outside that set, stage and confidence are `-`. Confidence is locate body quality. For `DAMOS`, stage and confidence are both `-` because that file is canonical. The page shows confidence as a whole percent, after source. A verified definition is not compared with its peers. Apache serves the page instead of a listing. `make stage` fails when a published image has no vehicle row. KP, CSV and XDF are generated from that JSON. A correction goes into the JSON, never into the zip.

## Layout

`DATE` is `YYYYMMDD`, the later of the last commit of the JSON and, for an ME7 image, `categories.json`. A commit whose message starts `chore(schema):` does not count. A file with no such commit uses its modification time. `make upload` is `rsync -a --delete` to `UPLOAD_DEST` (gitignored `local.mk`; `RSYNC_FLAGS=-n` is a dry run). A new date removes the previous zip. The first upload of this tree also removes the old loose files and `full/`.

`CORPUS` is a full [ecu-corpus](https://github.com/nyetlabs/ecu-corpus) clone when configured, else the `./ecu-corpus` submodule (xdfkit `docs/corpus.md`). A shallow submodule may not reach the commit, so the date is wrong; use the full clone.

Members keep undated names, so an XDF and its metadata file share a stem:

- `IMAGE.json`, copied from the corpus
- `IMAGE.kp`, `IMAGE.csv`, `IMAGE.xdf`, `IMAGE.meta.json`
- when the image family matches `ME7`: `IMAGE-tuner.xdf`, `IMAGE-tuner.meta.json`, `IMAGE-tuner.csv`, from `xdfkit --tuner` and `categories.json`

CSV is the WinOLS map list plus the scanned cell extremes (`Value min`, `Value max`, `Value min*1`, `Value max*1`). When the definition has `checksum`, the XDF names that ME7Sum slot. KP and CSV ignore the field. `8N0906018CB` is not published: it has no corpus definition.

A definition that changed since it was stamped is published as written. The JSON in the zip is still the corpus file.

## Located models

`me7parity corpus --submit` stores `defs/NAME.json` and sets that row's `def`. It does not commit, push, bump, or upload. Column and status rules are in `docs/parity.md`. `me7parity onboard` is how a new image enters the parity set (`testdata/parity/incoming/README.md`).
