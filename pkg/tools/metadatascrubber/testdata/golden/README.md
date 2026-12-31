# Golden files for the metadata scrubber

Each input `name.ext` is kept together with the exact result expected from
scrubbing it, `name.scrubbed.ext`, and the report, `name.json`. `TestGolden`
compares all three; `FuzzScrub` starts from the inputs.

The inputs are small but real. Metadata of the kind cameras, phones and
editors write was added by hand, so every byte of it is known, and none of it
describes a real person or place of residence.

| Input | Written by | Metadata added |
| --- | --- | --- |
| `photo-camera.jpg` | Chromium (canvas, JFIF with an ICC profile) | EXIF with orientation 6 and a GPS position, XMP, IPTC, a comment |
| `photo-clean.jpg` | Chromium | none: the file must come back unchanged |
| `screenshot-text.png` | Chromium (canvas) | `gAMA` and `pHYs` (kept), `tIME`, `tEXt`, `zTXt`, `iTXt` XMP, `eXIf` with orientation 3 |
| `photo-phone.webp` | Chromium (lossy, extended layout with an ICC profile) | EXIF with orientation 8 and a GPS position, XMP |
| `clip-phone.mp4` | Chromium `MediaRecorder` (VP9, fragmented) | `udta` with a location and iTunes-style tags, an XMP `uuid` box, leftover text in a `free` box |
| `clip-recorded.mp4` | Chromium `MediaRecorder` (H.264, fragmented) | none: only the recording times are cleared |
| `interview-broadcast.wav` | built by hand (PCM, 8 kHz) | `bext`, `LIST`/`INFO`, an `id3 ` chunk; the `cue ` chunk is kept |
| `interview-tagged.mp3` | built by hand (silent MPEG-1 Layer III frames) | ID3v2.3, APEv2, Lyrics3v2, ID3v1 |
| `print-chromium.pdf` | Chromium (print to PDF) | as written: title, creator, producer and dates |
| `report-ghostscript.pdf` | Ghostscript `pdfwrite` | as written: document information and an XMP metadata stream |
| `scan-with-photo.pdf` | built by hand | document information with an indirect string, an XMP stream, and `photo-camera.jpg` embedded as it is |
| `scan-edited-twice.pdf` | built by hand | the same file with an incremental update, which the scrubber reports as incomplete |

When the scrubber changes on purpose, record the new results with

    go test ./pkg/tools/metadatascrubber -run TestGolden -update

and check each changed output in a viewer before committing it: the picture,
video, sound or page must be exactly what it was.
