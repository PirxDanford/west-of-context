# RFC 0006: Save, Load, and Replay

Status: Implemented  
Author: Project contributors  
Date: 2026-09-29

Implementation evidence: [save.go](../../internal/game/save.go) serializes authoritative state, complete action history, random audit records, presentation-profile state, and accepted presentation artifacts in the initial 1.0.0 format, verifies integrity, and rejects unsupported save or embedded-story formats. [storage.go](../../internal/game/storage.go) atomically persists valid local saves and deletes them with their game while leaving exported copies independent. [presentation_media.go](../../internal/game/presentation_media.go) validates, sequences, stores, and retrieves accepted replay artifacts. Round-trip, unsupported-format rejection, deletion, profile, random-audit, and media-order coverage is in [engine_test.go](../../internal/game/engine_test.go). Shareable video export remains a separate proposal in RFC 0010.

## Summary

Specify portable game saves containing restorable state, complete action history, the game content needed to interpret it, and accepted presentation artifacts, with ordered replay and automatic cross-version conversion.

## Motivation

Conversation history is not a reliable save format: it may be truncated, rewritten, or unavailable to another model. The engine needs a portable way to preserve authoritative state and a clear policy for resuming or replaying a session as rules and content evolve.

## Guide-level explanation

Every save contains an engine-owned state snapshot and the complete ordered game action history; history is not optional. The snapshot restores the current game state, while history records how play reached it and supports inspection and replay. Accepted presentation artifacts are stored with sequence, action, and state-revision associations and replayed in order. Replay does not rerun actions or regenerate media. Player prompts, private external-client conversations, raw MCP request/response bodies, client UI state, and telemetry are not game-save data. A player-initiated video export is a separate feature proposal in [RFC 0010](0010-session-replay-video-export.md).

Each save contains the per-game immutable storyline copy and the SemVer values for game behavior, save format, and embedded storyline format/package. The MCP server version may be included as export provenance, but does not determine compatibility. These versions follow [ADR 0009](../adr/0009-use-semantic-versioning-for-compatibility.md). The game app must import every valid save produced by an earlier released version. It ships and runs any required, tested converters automatically; players are not expected to install migration tools or convert files manually. Conversion is atomic, preserves the source file, and preserves all game meaning. A major format version is used only when a breaking change cannot be avoided through compatible evolution; it does not remove the obligation to convert prior valid saves. Corrupt or tampered saves may be rejected, and older apps are not required to import saves created by future releases.

The save's embedded story copy preserves story-authored presentation profile definitions and optional `author_guidance` (at most 2 KiB UTF-8 per profile). The save also preserves the profile mode/configuration, the active stable profile ID and option values, and any profile transitions triggered by stable story event IDs. Compatible player systems can then use the same guidance after loading or during replay. These values affect presentation only; they do not change authoritative game state, events, or outcomes.

Snapshots preserve completed random outcomes as part of action history and include private audit data needed to verify or replay those outcomes. Importing a snapshot never reruns a completed random resolution. The pseudorandom generator's seed and internal state are not saved; importing starts a new stream for future actions, so the next random outcome after restore is not promised to match the outcome that would have followed in the original process. This preserves authoritative completed state without making generator internals part of the portable-save contract. These guarantees follow [RFC 0002](0002-determinism-rules-engine-and-anti-cheat.md).

Each game instance contains an immutable copy of the validated storyline package it started with. A portable save includes that per-game copy and all other required game data, so importing on another computer does not depend on external files, services, or an installed copy of the story. Game IDs are local to a player's game library and are not included in portable saves. Importing always creates a new local game instance with a new game ID; it never overwrites an existing game.

## Reference-level explanation

### Scope

- Define snapshot contents, identifiers, integrity, versioning, and portability.
- Include the per-game storyline package copy and define compatibility metadata for game version, save-format version, and storyline package/format version; treat MCP server version as optional provenance only.
- Define import behavior, including new local game identity and automatic conversion of every valid save from an earlier released version; imports never replace existing games.
- Specify save/load validation for corrupt or tampered snapshots and forward-version saves presented to an older app.
- Require complete action history and distinguish it from the restorable state snapshot; retain media accepted by the game app with action/state associations for ordered replay.
- Define replay guarantees and dependence on content, rules, engine version, and recorded random outcomes.
- Keep saves self-contained and limited to game data; define local export, deletion, and encryption expectations, and keep telemetry separate.
- Defer shareable video generation to [RFC 0010](0010-session-replay-video-export.md).

### Non-goals

- Choosing a cloud storage provider or user-account system.
- Guaranteeing identical generated narration or media during replay.
- Defining the game rules or randomness mechanics; see [RFC 0002](0002-determinism-rules-engine-and-anti-cheat.md).

### Random outcomes in saves

Save format 1.0.0 includes completed random checks in the payload's `random_events` array and `suggested_correction` where present in action history. Each random record identifies its action number, generator algorithm version, disclosure policy, and resolved check data, including individual dice, selection rule, modifiers, target, total, and pass/fail result. Public checks are also present in their action result; hidden check details remain in the save audit and are omitted from player-visible results and history. The payload integrity digest covers these records. Saves do not contain the generator seed or internal state. Import restores the recorded actions and random outcomes unchanged, then initializes a fresh stream for future actions.

The initial reader accepts save format 1.0.0 only; it does not claim compatibility with unpublished development formats. Each later release must include converters as needed so every valid save from an earlier released version remains importable. Unknown formats, corrupt data, and invalid integrity digests are rejected clearly rather than silently reinterpreted. The save-format version is independent of the game behavior version, following [ADR 0009](../adr/0009-use-semantic-versioning-for-compatibility.md).

The initial embedded storyline schema is 1.0.0 and includes check-bearing item-use fields, presentation profiles and profile events, authored spatial relations, and available scene perspectives. Package-container format, embedded storyline schema, save format, game behavior, and story content are independent version values; the first release starts each at 1.0.0.

### Presentation artifacts

Save format 1.0.0 stores presentation artifacts accepted by the game app in `presentation_artifacts` order. Each entry contains a monotonically increasing `sequence`, `kind` (`media` or `stop_audio`), the associated `action_number` when one exists, `state_revision`, MIME type and media bytes for media entries, and audio `loop`/`volume` settings when applicable. Media bytes are stored in the save payload and covered by its integrity digest. `display_game_svg` stores the rasterized PNG shown by the app. The app accepts PNG/JPEG images and WAV/Ogg Vorbis/MP3 audio; each artifact is limited to 16 MiB, a save may contain at most 64 artifacts and 32 MiB of media bytes, and the portable save limit is 64 MiB. `list_game_media` returns ordered metadata and `get_game_media(game_id, sequence)` retrieves captured bytes/settings for replay. Narration prompts and external AI conversation are not saved.

Replay guarantees artifact order, not wall-clock timing. Exporting a shareable video from a replay timeline is outside this format and is proposed separately in RFC 0010.

### Privacy, export, and deletion

A save contains game data only: game state, the immutable story copy, complete structured action history and random audit records, and presentation artifacts explicitly accepted by the game app. It does not capture external-client UI state, player prompts or private conversations, model/client memory, raw MCP envelopes, credentials, or telemetry. Accepted presentation artifacts are retained only as game-session artifacts under the limits above. Saves can contain hidden game facts and spoilers needed to restore the game; exporting one shares those facts with whoever receives the file.

Telemetry is not a game record: it is stored and governed separately, is never added to a save or replay video, and must not contain save contents, action history, media, prompts, or stable game IDs. See [RFC 0004](0004-mcp-behavior-and-telemetry.md) and [RFC 0009](0009-player-facing-app-telemetry.md).

Export and import are player-initiated operations on a self-contained local file; this RFC does not introduce cloud storage or accounts. The initial app does not add its own save-file encryption and must not imply that exported saves are confidential. Players are responsible for protecting exported files; future hosted or synced storage requires a separate security decision. Deleting a local game removes its save and associated media through the app's storage layer, but does not promise forensic erasure from filesystem or backup remnants.

## Drawbacks

Snapshots and replay introduce schema migration and compatibility obligations. Retaining detailed histories can increase storage needs and expose player-authored or sensitive content.

## Rationale and alternatives

Engine snapshots preserve state independently of the LLM's context and enable model changes mid-campaign. Conversation-only restoration is simpler but cannot guarantee integrity or completeness. Event-only replay may be compact and auditable but can fail across rules or content changes unless versions are pinned.

## Prior art

Several established approaches are relevant, but none should be adopted wholesale.

* [Event sourcing](https://martinfowler.com/eaaDev/EventSourcing.html) stores every state-changing event and reconstructs application state by applying the event stream, often using periodic snapshots as a performance optimization. It provides strong auditability, temporal queries, branching, and replay, but it also makes event schema stability and historical rule behavior part of the persistence contract. It further requires special handling for external queries and side effects during replay. For this game, the action history should remain an explicit, structured record that can support inspection and replay, while the snapshot remains the primary loadable representation. The engine must not claim exact replay across changed rules or external dependencies without the required version and randomness data.

* [SQLite's on-disk format](https://sqlite.org/fileformat2.html) demonstrates a durable application file format with explicit magic/version fields, compatibility rules, checksums, transactional recovery, and forward-compatible reserved space. This is useful prior art for save envelopes: identify the format, validate the complete file before importing it, distinguish readable from writable versions, and use integrity checks to reject partial or corrupted exports. The project does not need SQLite as a save container; a self-contained versioned JSON or binary envelope is sufficient for the small authoritative game state.

* [Godot's save-game guidance](https://docs.godotengine.org/en/stable/tutorials/io/saving_games.html) treats persistence as an application-defined selection of durable state, serialized through a deliberately chosen schema. It highlights the practical problems of object identity, scene reconstruction, JSON's limited data types, and loading order. That supports serializing this engine's explicit state fields and immutable storyline copy rather than dumping implementation objects, pointers, or presentation/UI state. It also supports reporting malformed records instead of silently skipping state during import.

* Deterministic simulation replays, including the replay systems used by simulation games, generally preserve an ordered input stream together with the simulation version and any required random seed/state. Their useful lesson is that replay is a verification and debugging contract, not merely a transcript: the engine must define whether it promises identical commands, outcomes, intermediate states, or only a best-effort reconstruction. This RFC therefore keeps replay guarantees conditional on pinned rules, content, and randomness, and does not treat narration or media output as deterministic game state.

Taken together, this prior art supports a hybrid design: portable saves contain a validated state snapshot and the immutable content needed to interpret it; action history is retained for inspection and replay; format and compatibility metadata are mandatory; and replay is rejected or explicitly downgraded when its rules, content, randomness, or external dependencies cannot be reproduced. Reviewed 2026-09-30.

## Unresolved questions

No save-contract decisions remain open. Shareable video export is a separate proposal in [RFC 0010](0010-session-replay-video-export.md); it does not change save contents or telemetry policy.

## Future possibilities

Snapshots could enable branching stories, shared campaigns, debugging, rewind, and cross-engine migration when compatible rules are available. Session-to-video export is explored separately in RFC 0010.

## Related records

- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0002: Determinism, Rules Engine, and Anti-Cheat](0002-determinism-rules-engine-and-anti-cheat.md)
- [RFC 0004: MCP Behavior and Telemetry](0004-mcp-behavior-and-telemetry.md)
- [RFC 0009: Player-Facing App Telemetry](0009-player-facing-app-telemetry.md)
- [RFC 0010: Session Replay Video Export](0010-session-replay-video-export.md)
- [ADR 0008: Identify Game Instances with Stable IDs](../adr/0008-identify-game-instances-with-stable-ids.md)