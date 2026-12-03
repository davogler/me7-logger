# Incoming images

This directory is gitignored apart from this file. `me7parity onboard` is the way in, after the image is in the corpus. Only `ecus/` and `oracle/` belong here. Scratch goes in `testdata/local/`.

Nothing under `testdata/` is for end users. Oracle and staging `.ecu` files here are parity fixtures only and are deprecated for logging. Users generate from their own ORI bin ([QUICKSTART.md](../../../QUICKSTART.md)).

A new flash image goes in the ecu-corpus tree at `images/<part>/PART-VERSION.bin` (`<part>` is the part number, with a trailing letter index removed). The name is the part number and software version stored in the image. `make` in that repo rebuilds `corpus.tsv` and places the file. Commit it there. `make corpus` in this repo moves the `./ecu-corpus` submodule up to that commit. `me7parity onboard` reads `./ecu-corpus`, scores every stem in `corpus.tsv` that is not yet in `images.yaml`, and prints the score. `--submit` adds them when every ME7Info row matches. The layout block is the scored image with the longest shared name prefix. Each new `layouts.yaml` id is commented with that image's part number. A duplicate layout, a second image of that layout, a short score, or a missing block is reported and left out. NAME is a prefix of the stem. Set `ME7INFO_EXE` to your [ME7Info.exe](https://github.com/nyetwurk/ME7L). `WINE` defaults to `wine`. An existing `.ecu` is left in place.

`--submit` restores both YAML files and the new golden when any ME7Info row is under 100%.

Corpus columns and `--submit` rules are in `docs/parity.md`.
