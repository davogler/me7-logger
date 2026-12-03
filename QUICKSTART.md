# Quickstart

The programs read `config/` beside the executable, symlinks resolved: the unpacked release, `build/` after `make`, or the `make install` directory (`/usr/local/lib/me7-logger`). A file missing there uses the built-in copy.

```bash
me7info probe image.bin       # one line per needle; --maps counts XDF maps
me7info generate image.bin    # writes ecus/image.ecu, and image.xdf beside the image if maps are found
me7info generate --full-xdf image-full.xdf image.bin
me7info place ref.json ref.bin dst.bin   # model on stdout, counts on stderr
me7logger log -p /dev/tty.usbserial -o log.csv image.bin session.cfg
```

Do not use anything under `testdata/` as a flash image, `.ecu`, or logging definition. That tree is internal, for parity tests only, and is deprecated for any other use. Run `me7info generate` on an original (ORI) bin of your own ECU and log with the `.ecu` it writes.

Half-duplex adapters echo TX onto RX; that echo is verified by default. Use `--no-echo` for adapters that do not loop (for example separate K and L). This is cable/host handling, not an ECU or `.ecu` setting.

`me7info generate` writes `Session` under `[Communication]` when the flash image has a development-session arm (common on ME7.1 `24BCD` / similar layouts). `me7logger` uses that for StartDiagnosticSession so `$23` RAM reads work; stock shapes omit the line and stay on `0x81`. `--session` overrides the `.ecu` value (unlike `--no-echo`, this is ECU protocol).

`image.xdf` is the tuner XDF: the maps listed in `config/categories.json` plus the maps at their axis addresses, in tuner categories. It names the ME7Sum slot for the image family. `--full-xdf` also writes every located map, with the rest under `Other`. (Parity scoring tiers for those names live under `testdata/parity` for developers only; do not use that tree as a sample pack.)

`--5120 auto` reads located PUMN, PUMX, and PUE and doubles mbar factors when only the doubled conversion sits in the 400–1200 mbar band. `--5120 on` doubles them. `--5120 off` leaves them.

`place` keeps a body that still matches on `dst.bin`. One code pointer, found once, moves the object. Anything else is left out. `-o` names the model file. Its origin is `auto`.

`session.cfg`:

```ini
ECUCharacteristics=ecus/image.ecu
SamplesPerSecond=10
nmot
rl
```

`-1` logs one sample and stops. Add your own rows in `config/user/measurements.yaml` and `config/user/maps.yaml`; the comments there list the fields.
