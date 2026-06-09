# videocut


[![Build Status](https://github.com/vearutop/videocut/workflows/test-unit/badge.svg)](https://github.com/vearutop/videocut/actions?query=branch%3Amaster+workflow%3Atest-unit)
[![Coverage Status](https://codecov.io/gh/vearutop/videocut/branch/master/graph/badge.svg)](https://codecov.io/gh/vearutop/videocut)
[![GoDevDoc](https://img.shields.io/badge/dev-doc-00ADD8?logo=go)](https://pkg.go.dev/github.com/vearutop/videocut)
[![Time Tracker](https://wakatime.com/badge/github/vearutop/videocut.svg)](https://wakatime.com/badge/github/vearutop/videocut)
![Code lines](https://sloc.xyz/github/vearutop/videocut/?category=code)
![Comments](https://sloc.xyz/github/vearutop/videocut/?category=comments)

`videocut` is a small ffmpeg wrapper for GoPro-style video workflows.

## Install

```
go install github.com/vearutop/videocut@latest
$(go env GOPATH)/bin/videocut --help
```

Or download binary from [releases](https://github.com/vearutop/videocut/releases).

### Linux AMD64

```
wget https://github.com/vearutop/videocut/releases/latest/download/linux_amd64.tar.gz && tar xf linux_amd64.tar.gz && rm linux_amd64.tar.gz
./videocut -version
```

### Macos Intel

```
wget https://github.com/vearutop/videocut/releases/latest/download/darwin_amd64.tar.gz && tar xf darwin_amd64.tar.gz && rm darwin_amd64.tar.gz
codesign -s - ./videocut
./videocut -version
```

### Macos Apple Silicon (M1, etc...)

```
wget https://github.com/vearutop/videocut/releases/latest/download/darwin_arm64.tar.gz && tar xf darwin_arm64.tar.gz && rm darwin_arm64.tar.gz
codesign -s - ./videocut
./videocut -version
```


# Usage

`videocut` has three modes:

- `cut` to trim a clip into a lossless `.ts` intermediate
- `merge` to concatenate `.ts` clips into a final `.mp4`
- `mix` to add external audio to a video

## Cut

Trims a clip from a source video and writes a `.ts` file.

```bash
videocut cut -i GH010297.MP4 -s 15s -t 5s
```

Defaults:

- output name: `<input>.<start>.<duration>.ts`
- example: `GH010297.15s.5s.ts`

Flags:

- `-i` input video
- `-s` start time
- `-t` duration
- `-o` output path

Internally this uses:

- `ffmpeg -c copy`
- `-bsf:v h264_mp4toannexb`
- `-f mpegts`

## Merge

Finds all `*.ts` and `*.TS` files in a directory, orders them by filename rules, and merges them into a final `.mp4`.

```bash
videocut merge -dir intermediates -o merged_final.mp4
```

Defaults:

- input directory: `.`
- output: `merged.mp4`

Flags:

- `-dir` directory to scan for `.ts` inputs
- `-o` output path

Merge flow:

1. Read all `.ts` files from the directory
2. If filenames match `<input>.<start>.<duration>.ts`, sort by:
    - `<input>` ascending
    - numeric `<start>` ascending
3. Otherwise sort by filename ascending
4. Build a concat list
5. Run ffmpeg concat copy
6. Write final MP4 with `-movflags +faststart`

## Mix

Adds external audio to a video file.

```bash
videocut mix \
  -i merged_final.mp4 \
  -audio music.mp3 \
  -s 38m13s \
  -vol -4dB
```

Flags:

- `-i` video input
- `-audio` external audio input
- `-s` audio start offset, default `0`
- `-vol` audio gain adjustment, default `-6dB`
- `-o` output path, default `<original-base>.mixed.mp4`

Behavior:

- loops the audio track
- starts audio at the requested offset
- applies the volume adjustment
- mixes audio with the video's existing audio
- copies the video stream and re-encodes audio as AAC

## Notes

- `cut` and `merge` are designed to preserve lossless video stream copying where possible.
- `mix` re-encodes audio because it is combining streams.
