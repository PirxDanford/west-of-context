# Media Codec Profile

This document is the machine-readable media contract for West of Context integrations. A media-producing AI tool should use the first applicable profile below and return the declared MIME type with standard base64 bytes when calling an MCP display tool.

## Current Profiles

| Purpose | MIME type | File extension | Codec/container | Status | Generation guidance |
| --- | --- | --- | --- | --- | --- |
| Scene art | `image/png` | `.png` | PNG | Supported now | Use for text, UI-like art, transparency, and lossless illustrations. |
| Scene art | `image/jpeg` | `.jpg` or `.jpeg` | JPEG | Supported now | Use for photographic or painterly art without transparency. |
| Short sound effect | `audio/wav` | `.wav` | PCM signed 16-bit little-endian | Native UI playback supported | Prefer mono, 44.1 kHz, and keep clips short. |
| Music or ambience | `audio/ogg` | `.ogg` | Ogg container with Vorbis audio | Native UI playback supported | Prefer 44.1 or 48 kHz; use quality-based lossy encoding. |
| Compatibility audio | `audio/mpeg` | `.mp3` | MPEG-1 Layer III | Native UI playback supported | Use when a downstream client specifically requests MP3; 128-192 kbps is a reasonable default. |
| Vector scene source | `image/svg+xml` | `.svg` | SVG 1.1-compatible markup | Supported through rasterization | Use only for self-contained, bounded scene art; do not include scripts, external references, or animation. |

Native audio playback is available in UI mode through the MCP `play_game_audio` and `stop_game_audio` tools. `--mcp-only` has no native player, so clients using that mode must play audio themselves.

## Deferred Video Profiles

Video is not currently accepted by the native game window or storyline package importer. For external clients that explicitly request a video artifact, use one of these interoperability profiles and label it as external-only:

| Purpose | MIME type | Container | Video codec | Audio codec | Status |
| --- | --- | --- | --- | --- | --- |
| Broad desktop compatibility | `video/mp4` | MP4 | H.264/AVC | AAC-LC | External-only, deferred native support |
| Open web-oriented delivery | `video/webm` | WebM | VP9 | Opus | External-only, deferred native support |

Do not generate video for the current native display path unless the caller explicitly asks for an external video file. Do not use H.265/HEVC, AV1, ProRes, GIF, or animated SVG as a default: support and playback behavior are not part of the current contract.

## Generation Contract

Media tools should return a structured result equivalent to:

```json
{
  "game_id": "local-game-id",
  "state_revision": 12,
  "mime_type": "audio/ogg",
  "audio_base64": "<standard-base64-without-a-data-uri-prefix>",
  "loop": false,
  "duration_ms": 2400
}
```

Rules for generated media:

1. Use the exact MIME type from the tables; do not infer it only from a filename.
2. Send raw standard base64 bytes, not a `data:` URI and not a markdown attachment.
3. Associate presentation media with the `game_id` and `state_revision` used to create it.
4. Treat media as presentation-only. It must not encode commands, quest state, or hidden facts that the engine did not expose.
5. Prefer short, bounded assets. The caller should state duration, sample rate, channels, and bitrate when those affect playback or size.
6. Keep generated audio and video free of external URLs, scripts, executable payloads, and embedded package dependencies.

## Asset Packaging

RFC 0007 version 1 currently permits only PNG and JPEG package assets. Audio files created under this profile are client media until a future package-format amendment adds validated audio entries, size limits, duration limits, and playback semantics. Video remains outside package installation entirely for now.

## Selection Guidance For AI Tools

- For a scene still: create PNG when transparency or crisp text matters; otherwise create JPEG.
- For a one-shot sound: create PCM WAV when latency and editing fidelity matter.
- For music, ambience, or voice: create Ogg Vorbis by default.
- Create MP3 only for a client that explicitly requires it.
- Create MP4 or WebM only when an external video-capable client explicitly requests video.
- Never assume that a generated file changes authoritative game state or that the game can play a format merely because it can be generated.