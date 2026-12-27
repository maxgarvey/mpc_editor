# internal/pgm

Reads and changes the program files (`.pgm`) of the MPC 1000 and 500, also those saved by JJOS2XL.

A `Program` is the 10,756 bytes of its file. `Pad`, `Layer` and `Link` (a Q-Link slider) are small values that say which
part of it they mean; a setting is read and written there at once. So what isn't understood stays as it was.

```go
p, err := pgm.Open("KIT.PGM")               // or pgm.New(), or pgm.Parse(data)
l := p.Pad(0).Layer(0)                      // A1, layer 1
err = l.SetSound("KICK")
err = l.SetSemitones(-1.5)
err = p.Pad(0).Set(pgm.MuteGroup, 1)        // a value that doesn't fit is an error and changes nothing
cutoff := p.Pad(0).Get(pgm.Cutoff1)
err = p.Save("KIT.PGM")
```

| File | What |
|---|---|
| `field.go` | Every setting as a `Field`: its name, its limits, the names of its values, and what a new program has |
| `layout.go` | Where each field is, once for Akai's files and once for JJOS's |
| `program.go`, `pad.go`, `notes.go` | The program, its pads, layers and sliders, and the two tables of notes |
| `copy.go` | A pad copied to another program, also from Akai's layout to JJOS's and back, as JJOS translates it |
| `diff.go` | `Diff` lists the bytes that differ between two files, `Describe` names an offset |

`PointNote` and `SetMark` write single bytes that an editor shouldn't touch, to find out on an MPC what they do
([`cmd/genpgm`](../../cmd/genpgm/README.md)).

## File Layout

```
0x0000   File header (size, version string "MPC1000 PGM 1.00")
0x0018   64 pads × 0xA4 bytes each
0x2918   64 bytes: pad → MIDI note (one byte per pad)
0x2958   128 bytes: MIDI note → pad (one byte per note; 64 = no pad)
0x29D8   MIDI program change byte
0x29D9   2 sliders × 13 bytes
0x2A04   End (= Size)
```

Each pad occupies `0xA4` bytes at `0x18 + padIndex * 0xA4`. Layers are sub-ranges within that, then envelope, filters, and mixer.

### Programs saved by JJOS2XL

JJOS2XL writes files of the same size with the version `MPC1000 PGM 6.00` (`Program.IsJJOS`). `layout.go` holds what differs; fields are read and written in the file's own places:

- 3 layers a pad instead of 4 (`Pad.Layers`). The fourth layer's place holds other settings.
- Pads A1-D16 always play notes 36-99. `SetNote` and `RepairNotes` do nothing.
- The envelope has sustain (`+0x69`) and release (`+0x6A`), and no decay mode. Velocity→level is stored as 100 minus the value.
- The output (`+0x91`) is one higher than Akai's; 0 is the track's own output (`TrackOutput`).
- `+0x60` is the place of layer 1's sound in the sorted folder (`NumberSounds`).
- The slider section isn't decoded, so `Links` is 0 and its bytes are kept.

These were read from files saved by JJOS2XL 3.89 on an MPC1000 (`testdata/jjos/`). Files we edit haven't been loaded on the hardware from this editor yet.

## Design Notes

- Pads 0–63 span all banks: bank A = 0–15, B = 16–31, C = 32–47, D = 48–63.
- The two MIDI tables must agree. `Pad.SetNote` updates both, and `RepairNotes`, which the server calls for every program it opens, fixes stale note→pad entries left by editors that only write pad→note (consistent entries, including which pad wins when two share a note, are kept). `PadForNote` reads the note→pad table. Both tables are consistent, with no shared notes, in every Akai factory program. Which table the hardware actually trusts is unverified. [`cmd/genpgm`](../../cmd/genpgm/README.md) generates probe programs for finding out on real hardware. The MPC500 firmware also keeps both tables in memory (pad→note at program + 0x1ED8, note→pad at + 0x1F08), so the hardware maintains both.
- Shared notes: the only public hardware-saved program with two pads on one note is seaweedfactory/MPC1000 `KEYMAP3.PGM` (saved under JJOS). Its chromatic layout stops at note 98, so pad indices 62 and 63 both play 98, and its note→pad entry for 98 is 62, the lower pad. `RepairNotes`'s lowest-pad rule picks the same pad. That shows what JJOS writes on save, not which pad incoming MIDI triggers, which is still unverified.
- "No pad" may not always be 64. antonhornquist/pgm-rb `test/original.pgm` uses **48** for every unmapped note, and the MPC500 has 48 pads, so the value may be the saving model's pad count (unverified; the file's origin is unknown). `RepairNotes` rewrites those entries to 64.
- Pad byte 0x65 and slider byte 0x01 are undocumented but always 1 in hardware files, including all 13 Akai factory programs; `New` writes 1 to match.
- A layer is empty when its name's first byte is 0. Deleting a sample on the hardware zeroes only that byte and leaves the rest of the old name behind (Akai's factory programs contain names like `\0J_KICK`), so never treat trailing name bytes as meaningful.
- Velocity→attack (`+0x69`), velocity→start (`+0x6A`) and velocity→tune (`+0x70`) are named from the MPC500 OS 1.31 firmware (the Open500 projects' reading of its Program-menu getter, 0–100 each), not from MPC1000 files. That code reads the same pad layout and every other offset it reads matches this package's, so the names are probably right for the MPC1000 too. They are zero in every public program examined, and the package does not model them yet.
- Pad `+0x60` (2 bytes, signed LE) is not modelled. It is non-zero on about 100 pads of Akai's factory programs, roughly follows layer 1 tuning ÷ 10 without matching it, and is set on some untuned pads. Since the buffer is saved verbatim, the editor preserves it.
- Factory defaults are not settled. Akai's factory programs have blank pads with layer levels 100 (all 4 layers) and FX send level 100, but `New` follows a new program saved by an MPC 1000 (70 and 33). Evidence points both ways: the MPC500 firmware's pad reset uses layer level 70, while stigi/mpc1k-node `Program01.PGM` (the MPC's default program name, origin OS unknown) is that same blank with the drum note layout and layer levels 100. It also has non-zero bytes in the 17-byte tail at 0x29F3 that every other file leaves zero. Factory drum kits use a drum note layout (A1=37, A2=36, A3=42, A4=82, …); factory instrument programs use chromatic from 35.

## Related Modules

| Module | Relationship |
|--------|-------------|
| [`internal/seq`](../seq/README.md) | Reads `.pgm` to resolve MIDI note → pad mappings for sequence display |
| [`internal/samples`](../samples/README.md) | Finds the files of a program's samples and puts new ones on pads |
| [`internal/server`](../server/README.md) | Owns the active `*Program` in `Session`; handlers go through `Pad` and `Layer` |
| [`cmd/genpgm`](../../cmd/genpgm/README.md) | Builds hardware probe programs and lists what differs in saved files with `Diff` |
| [`internal/scanner`](../scanner/README.md) | Extracts `midi_pgm_change` and pad-sample assignments from `.pgm` files for the catalog |

## Sources

- Stephen Norum's PGM spec: https://www.mybunnyhug.org/fileformats/pgm/
- Files saved by an MPC 1000 with Akai's OS and with JJOS2XL (`testdata/jjos/`)
- MPC500 firmware notes (Open500): https://github.com/LA-2500/Open500-LA, https://github.com/M45K/open500
