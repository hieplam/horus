---
family: ace-step
workflow: workflows/music-fast
seed: 11
duration_seconds: 60
bpm: 100
key: D major
---

# River harbour song

Use it with the tool `generate_music` as a start for a calm song with a clear
voice. Change the instruments in the style and write your own lyrics.

## Style

```text
Acoustic folk pop, fingerpicked steel guitar, upright bass, brushed drums, strings in the chorus, warm male voice, clear and close mix
```

## Theme

```text
A hopeful morning on a river harbour. A small boat leaves and will come home.
```

## Lyrics

```text
[Verse]
The lamp is out, the harbour wakes
A small boat turns to meet the day
The baker opens up his door
And bread and salt are on the way

[Verse]
A red scarf waves above the wall
The gulls go round, the children run
The rope is loose, the oars are wet
The river carries us to the sun

[Chorus]
Row on, row on, the light is wide
We leave with morning and the tide
Row on, row on, and when it's done
We bring the evening home as one

[Verse]
We pass the mill, we pass the bridge
The fields are gold on either side
An old man lifts his hat to us
And we sing back across the tide

[Chorus]
Row on, row on, the light is wide
We leave with morning and the tide
Row on, row on, and when it's done
We bring the evening home as one

[Outro]
We bring the evening home as one
```

## Result

- Status: verified
- File: `workflows/music-fast/examples/river-harbour-en.mp3`
- Run (2026-12-25): `horus generate-music -workflow music-fast -style-file style.txt -theme-file theme.txt -lyrics-file lyrics.txt -duration-seconds 60 -language en -bpm 100 -key "D major" -seed 11`
- Time: 7.1 s on an AMD GPU with 32 GB of VRAM. Length 60.00 s, mean volume -14.0 dB.
- Check: Whisper small reads the words back with small errors. The song ends in the second chorus: 60 seconds do not hold all the lyrics.
