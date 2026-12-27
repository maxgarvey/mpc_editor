# internal/samples

Connects the names in a program with WAV files, and puts new files on pads. No HTTP.

| Function | What |
|---|---|
| `Find(name, dirs...)` | The file of a sample, from the first directory that has it |
| `FromFiles(paths)` | Samples of the WAV files among paths, with names the MPC can take (16 letters), and a `Summary` |
| `Fill(program, table, refs, first, stack)` | One sample on each pad with a free layer, or stacked on as many layers as there are |
| `Spread(program, table, refs)` | An instrument of samples with notes in their names (`Piano C3`, `Bass F#1`, `Bb2`): every pad plays the nearest one, tuned to its note |
| `Audible(pad, layer)` | Gives a layer that would be silent the settings of a new one |

`Table` remembers which file each layer of the open program plays.

C3 is MIDI note 60. `Spread` gives A1 note 35 and the other pads the notes above it; JJOS's pads keep theirs.

Used by the handlers in [`internal/server`](../server/README.md).
