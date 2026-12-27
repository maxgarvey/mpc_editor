# internal/midi

Writes and reads Standard MIDI Files (type 0).

- `FromSlices(starts, length, rate, bpm)` plays the slices of a loop one after the other, each until the next one starts:
  the first on note 35 (`StartKey`, pad A1 of a new program), the others above it.
- `Sequence` is a list of events with 96 ticks a beat, as on the MPC. `AddNote` adds a note, `Save` and `Write` make the file.
- `ReadMIDI` and `ParseMIDI` read one back.

## Related Modules

| Module | Relationship |
|--------|-------------|
| [`internal/audio`](../audio/README.md) | `Slicer.Starts` are what `FromSlices` takes |
| [`internal/seq`](../seq/README.md) | Shares the 96 PPQN resolution and the factory note mapping (bank A = notes 36–51) |
| [`internal/server`](../server/README.md) | `handlers_slicer.go` calls it when slices are exported |

## References

- MIDI 1.0 Standard MIDI File specification
- MPC factory MIDI note mapping: bank A = notes 36–51 (see [`docs/seq-format.md`](../../docs/seq-format.md))
