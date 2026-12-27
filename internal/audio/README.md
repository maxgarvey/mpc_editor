# internal/audio

Reads and writes WAV files, cuts loops into slices, and measures waves for drawing.

## Slicer (`slicer.go`)

```
sl := NewSlicer(sample)          cuts at the hits
sl.SetSensitivity(200)           looks for them again; more finds softer hits (default 130)
sl.Select(i), sl.Step(1)         one slice is selected
sl.Nudge(100), sl.Split(), sl.Join()   move its start, halve it, join it with the one before
sl.Slice(i), sl.Export(dir, "loop_")   a slice as a sample; loop_01.wav, loop_02.wav, ...
sl.Tempo()                       BPM, if it is a loop of 1, 2, 4, 8 or 16 bars
```

The slices follow each other without gaps, so together they are the whole sample.

A hit is where the level rises: every 256 frames the loudness (RMS) of 1024 frames is compared with the mean of the
eight before. Above `1 + 85/sensitivity` times that is a hit, if it isn't softer than 3 % of the loudest. This is done for
the sound as it is and for its treble, where a hat over a long bass note still shows. The start is then found to 64
frames and moved back to where the wave crosses zero. Hits closer than 60 ms count as one.

`Tempo` takes the whole length for 4, 8, 16, 32 or 64 beats, whichever gives 70 to 140 BPM.

## WAV I/O

- `OpenWAV` / `ReadWAV`: reads RIFF/WAVE, PCM format 1 only (16-bit LE assumed). Skips unknown chunks.
- `ReadWAVHeader`: reads format + frame count without loading PCM data into memory (used by the workspace scanner).
- `Sample.SaveWAV` / `WriteWAV`: writes a standard RIFF/WAVE file.
- `Sample.Channels`: the values of each channel. `Sample.Cut(from, to)`: a copy of some frames.

## Waveform (`waveform.go`)

`Peaks(wave, n)` gives the lowest and highest value of n stretches. The server sends them as JSON and the browser draws them.

## Transcoding (`transcode.go`)

- `TranscodeToWAV` has `ffmpeg` convert other formats (`IsTranscodable`).
- `NormalizeWAVForMPC(src, dst)` copies a WAV in the form the MPC takes: 16-bit/44.1 kHz files as they are, anything else through `ffmpeg`. Used by every sample-assignment path in the server.

## Related Modules

| Module | Relationship |
|--------|-------------|
| [`internal/midi`](../midi/README.md) | `FromSlices` makes the MIDI file that plays the slices |
| [`internal/server`](../server/README.md) | `Session.Slicer` holds the active slicer; handlers in `handlers_slicer.go` and `handlers_audio.go` drive the pipeline |
| [`internal/scanner`](../scanner/README.md) | Uses `ReadWAVHeader` to extract format metadata without loading PCM data |
