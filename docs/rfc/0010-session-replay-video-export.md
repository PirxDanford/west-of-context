# RFC 0010: Session Replay Video Export

Status: Implemented

Author: Project contributors  
Date: 2026-09-30

Implementation: the app reviews a fixed saved-game snapshot and exports local MP4 using the separate Rust encoder. Replay frames use the same play-view template, styling, and content renderer as the live view, populated only from the saved replay. Scrollable text areas are expanded and the view is fitted into the video frame; details never saved cannot be reconstructed. Packaging and packaged release validation belong to RFC 0012.

On Windows, set `WEST_OF_CONTEXT_NATIVE_REPLAY_TEST=1` and `WEST_OF_CONTEXT_REPLAY_ENCODER` to the built encoder, then run `go test -tags production ./internal/gameui -run ^TestNativeReplayView$ -count=1 -timeout 60s` to exercise the native WebView2-to-MP4 path.

## Summary

Propose a player-initiated way to export an ordered game-session replay as a video file suitable for sharing on common video platforms. This is a presentation export, not a new game-save format, a simulation replay, or telemetry collection.

## Motivation

RFC 0006 preserves game history and accepted presentation artifacts so a session can be inspected and replayed in order. A portable save is useful for continuing a game, but it is not a video a player can directly share. Players should be able to turn a replay into a standalone video without exposing private client conversations or hidden game state by accident.

## Guide-level explanation

The player explicitly chooses a saved session and starts an export. The app builds a video from the replayable, player-visible game presentation and presentation artifacts accepted by the app, following their saved order. The export does not call game actions, alter the save, rerun randomness, contact an external narrator, or upload anything. The player reviews and chooses where to save or share the resulting file.

The video is not a complete record of external MCP clients. It must not capture another app's window, prompts, private conversations, client memory, credentials, or telemetry. Story secrets and hidden game state are excluded from the rendered video unless a future explicit spoiler-export option is separately approved.

## Reference-level explanation

### Scope

- Define a replay timeline sourced from the saved action history and accepted presentation artifacts in RFC 0006.
- Define what player-visible game UI and saved artifacts can appear in the exported video.
- Define export initiation, progress, cancellation, destination selection, failure handling, and whether the player can preview the result.
- Choose a broadly playable video container, codecs, resolution, and audio policy suitable for sharing on common platforms.
- Keep export local and explicit; never upload or publish automatically.
- Keep video bytes and export metadata outside the authoritative save and outside telemetry.
- Ensure exporting never changes game state, action history, save integrity, or state revision.
- Build and integrate the replay encoder, document how it is located, and validate export without requiring a packaged release.

### Proposed replay contract

- The saved snapshot and action history identify the session; accepted presentation artifacts are played in their recorded order.
- Replay uses recorded game outcomes and media. It does not invoke the engine to replay actions or regenerate narration, images, or audio.
- The export contains only content rendered or explicitly accepted by the game app for that game session. It does not record the desktop or external client.
- The player can cancel an export without changing the source save. Incomplete output is discarded or clearly marked incomplete.
- The app does not transmit the video, save, or replay timeline. Sharing is a separate player action outside the app's automatic behavior.

### Initial export decisions

- Export the game's own play view as shown by the app during replay, not a separate scene-only layout and not the whole desktop. The app's play view reserves a blank rectangular area where a creator may add prompts or other overlays later. Those external overlays are not part of the exported video.
- Game text appears as it does in the app's play view. The exporter does not add a separate caption or subtitle track.
- The player can mute saved audio artifacts or choose their playback volume for export. The app does not add a soundtrack.
- Use MP4 with H.264 video and AAC audio at 1920x1080 in a 16:9 frame as the YouTube-oriented default.
- Offer slow, normal, fast, and manual advance-on-click pacing. In manual mode, the current replay view remains on screen until the player clicks; that wait becomes its duration in the exported video.
- Allow an optional intro or disclaimer before the replay. The player chooses which available elements to include, or skips the intro entirely.
- Target Windows first for video export. Support on other operating systems follows the platform decisions and validation in [RFC 0012](0012-desktop-platform-support-and-release-validation.md).

### Privacy and spoilers

A replay video is a new, player-shareable artifact and may reveal scene details or action outcomes. Before finalizing, the app must make the selected game's identity clear and provide a preview or equivalent content check. This check is separate from the optional intro: the player may omit the intro without skipping the content check. The exported video must not include hidden engine state, private random audit data, telemetry, filesystem paths, external client prompts/conversations, or model/client memory. The save itself may contain hidden game state; video export must not expose it merely because it is present in the save.

The initial proposal favors no spoiler mode: export only the presentation visible during ordinary play. A future option to intentionally include spoilers would require an explicit selection and clear warning.

### Relationship to saves and telemetry

RFC 0006 remains the contract for portable saves, complete structured game history, accepted media artifacts, and ordered replay. This RFC defines only an optional video rendering/export of that replay. Video export output is not written back into the game save and is never telemetry. RFC 0009 proposes on-demand, player-reviewed diagnostic reports and prohibits collecting exported media or its contents.

## Non-goals

- Recording arbitrary desktop activity or external MCP client windows.
- Capturing the player's prompt, external chat, private model response, or client-local state.
- Reconstructing gameplay by re-executing recorded actions.
- Automatic upload, publishing, account creation, or cloud storage.
- Replacing portable save files or action history with a video.
- Packaging the encoder or validating packaged platform releases; see RFC 0012.

## Drawbacks

Video encoding adds platform and codec dependencies, export time, storage use, accessibility expectations, and potential licensing obligations. A replay can only include content preserved by the game save; it cannot recreate missing narration or external-client visuals.

## Rationale and alternatives

A locally generated video gives players a familiar shareable artifact while preserving the game's data-only save contract and keeping external client content private. A generic screen recorder could capture more of a session, but it also captures unrelated windows and private information, so it is not the app's replay-export mechanism. A video made from the saved replay is reproducible only to the extent that the saved presentation artifacts and timeline are complete.

## Unresolved questions

The product choices above are settled. Packaging, packaged accessibility and codec validation, and distribution licensing review are tracked under RFC 0012.

## Future possibilities

Future versions could offer selectable layouts, captions, chapters, accessibility tracks, or an explicit spoiler-inclusive export mode without changing game state or portable save semantics.

## Related records

- [RFC 0005: Scene Descriptor Schema and Rendering Pipeline](0005-scene-descriptor-schema-and-rendering-pipeline.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0008: Game Application Shell and Player Interface](0008-game-application-shell-and-player-interface.md)
- [RFC 0009: Player-Reviewed Diagnostic Reports](0009-player-facing-app-telemetry.md)
- [RFC 0012: Desktop Platform Support and Release Validation](0012-desktop-platform-support-and-release-validation.md)