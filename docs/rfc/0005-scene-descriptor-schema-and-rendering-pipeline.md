# RFC 0005: Scene Descriptor Schema and Rendering Pipeline

Status: Implemented  
Author: Project contributors  
Date: 2026-09-29

Implementation evidence: the player-visible `game-scene` resource projects the current location, its visible entities/exits, story-authored `spatial_relations` and `available_perspectives`, and the active presentation profile in [server.go](../../internal/mcpserver/server.go) using context from [engine.go](../../internal/game/engine.go). Story validation and deep-copy behavior are covered in [engine_test.go](../../internal/game/engine_test.go), package format 1.0.0 in [library.go](../../internal/storylib/library.go) and [library_test.go](../../internal/storylib/library_test.go), and the MCP scene resource in [server_test.go](../../internal/mcpserver/server_test.go). Accepted media display/playback, ordering, save/load, and replay use the contracts in RFC 0006. The game generates no media and applies no game-side media deadline.

## Summary

Define the complete player-visible scene information exposed to clients and the app's optional display/playback path for externally created presentation media.

## Motivation

Player clients need complete, story-authored scene facts to present a scene from an available point of view. The game must remain fully playable when no renderer is installed. The app accepts, validates, and displays or plays supported client-created media; it does not generate media or orchestrate external renderers.

## Guide-level explanation

The engine exposes current player-visible scene data, including visible entities, exits, story-authored spatial relations, and available points of view. The player client decides whether and how to use that data. It may send client-created media to the native app for display or playback. That media does not change authoritative state or gate the next game action.

## Reference-level explanation

### Scope

- Define a complete player-visible scene projection that carries the information needed for presentation; game identity and state revision identify the described state, without a separate descriptor-version field.
- Cover location, entities, mood, lighting, notable visual elements, and relevant continuity constraints.
- Establish a still-image-first demonstrator that can be tested without a model provider.
- Specify how scene information is exposed to player clients; rendering and any modality-specific protocol projection are separate concerns.
- Keep the common descriptor independent of named AI/rendering providers while carrying rich player-visible scene information.
- Define the app's validation and display/playback behavior for supported client-created media and its association with game state.
- Require app-accepted media to be retained in game saves for session replay.
- Preserve a useful text-only experience when the rendering layer is absent or unavailable.

### Initial demonstrator contract

A player-side client creates artwork from current player-visible scene context. It can send PNG or JPEG bytes with `display_game_image(game_id, state_revision, image_path | image_base64, [mime_type])`, or author self-contained SVG markup and send it with `display_game_svg(game_id, state_revision, svg)`. The native app displays either format only when the game ID and state revision match the current scene. It validates raster uploads and rasterizes SVG source to PNG within configured input and output limits. Accepted raster images and rendered SVG PNGs are saved as presentation artifacts. The game executable contains no image-generation model or artwork-authoring code. Native WAV/Ogg/MP3 playback is supported; video and music generation remain deferred.

The scene resource must contain all relevant story-authored, player-visible information needed to present the current scene without relying on hidden engine state or undocumented follow-up data. It does not carry a separate descriptor `schema_version`; `game_id`, `game_version`, and `state_revision` identify the game state being described. The initial required scene information is:

- `game_id`, `game_version`, and `state_revision`: identify the exact game view being rendered.
- `location.id`, `location.name`, and optional `location.description`.
- `location.entities`: only visible entities, each with its stable ID, player-visible name, and optional player-visible description.
- `location.exits`: player-visible exits, each with direction and destination identity/name.
- `location.spatial_relations`: story-authored spatial relationships among visible entities, each with `subject_id`, an author-defined relation label, and `object_id`. The client must not invent canonical relationships from descriptive prose.
- `location.available_perspectives`: story-authored points of view available in this scene, each with a location-scoped stable ID and player-visible label/description. The client may select one for presentation; selection remains on the client, is not sent as a game action, and does not change game state, outcomes, or saves.

Optional `visual_hints` may provide mood, lighting, palette, and composition guidance. These hints are presentation inputs, not authoritative rules. The game context and scene resource carry the active story-authored presentation profile separately from canonical scene facts. The profile has a stable ID and the standard fields `narration_intensity`, `voice_style`, and `visual_style`; the story defines which bounded values are available. Optional freeform `author_guidance` may add further stylistic direction, limited to 2 KiB of UTF-8 text per profile. This text is untrusted, author-provided presentation data, not executable instructions or canon; it is included at the author's risk, may be ignored by the player system, and must not override canonical facts or state. Story authors may bind profile changes to explicit stable event IDs. The active profile is identified for the state revision in game context and the scene resource. The profile guides the player system's LLM or renderer but does not change events, outcomes, or game state, and the game cannot enforce how the player system uses it. The descriptor excludes hidden entities and facts, private quest flags, item-use rules, and other internal state. The renderer must treat the descriptor as data and cannot call game mutation operations.

An image display request carries `game_id` and `state_revision`, plus either MIME type and base64 PNG/JPEG data or SVG source text. The game accepts PNG and JPEG input within configured byte and dimension limits, verifies the payload type, bounds SVG input and rendered dimensions, and rejects requests for stale revisions. Image display is presentation-only: it does not change game state or delay gameplay. Accepted media is associated with its game and scene/state revision and retained in the game save for session replay; it is presentation history, not a gameplay action. If no image is available or validation fails, the text scene remains usable.

The native app exposes `display_game_image`, `display_game_svg`, `play_game_audio`, and `stop_game_audio` only in UI mode. The app does not generate images or other media: it only validates, displays, rasterizes SVG supplied by a player client, and plays supported audio. Accepted media and audio-stop events are stored in the game save in presentation order. The supported types, limits, and replay contract are implemented and defined in RFC 0006 and [Media Codec Profile](../media-codecs.md); they are not open questions in this RFC. `list_game_media` returns ordered artifact metadata and `get_game_media(game_id, sequence)` retrieves captured bytes/settings for replay. None of these tools changes authoritative game state. Video generation remains out of scope.

The app does not determine whether player- or author-supplied text or media is lawful or rights-cleared. Authors and players are responsible for the material they create or submit and for using it lawfully. Any user-facing notice belongs in the app's applicable terms/disclaimer, not in each scene descriptor; this is not a substitute for legal review.

### Product direction: session media and replay

Media generation may remain entirely in the player's AI system or another external renderer; the shared descriptor and integration must not be tailored to named AI providers. The game app retains each accepted artifact in the game save, associated with the game, action number, state revision, MIME type, and presentation sequence. Audio loop and volume settings are retained. Media generated or kept only in an external player system is not part of that record. RFC 0006 defines the portable save/replay contract and limits.

Scene data carries the complete relevant player-visible facts authored for the current scene, including any authored spatial relationships and available points of view. Keep those canonical facts distinct from optional style hints and the selected story-authored presentation profile. A profile may change tone or descriptive explicitness for the same authored events, but must not change event order, outcomes, or authoritative facts. Clients choose the presentation and any available viewpoint; the game app only renders or plays media supplied to it. No modality-specific projection or wire/payload optimization is proposed now. RFC 0009 proposes opt-in telemetry that may provide coarse evidence about payload sizes, usage, and latency; only evidence of a real problem should trigger a separate protocol-optimization proposal. No hidden game information is exposed.

### Non-goals

- Tailoring scene requests to a named rendering provider or model.
- Requiring every modality to be generated or displayed by the game app.
- Generating images, audio, video, or music in the game executable.
- Letting renderer output author or mutate world state.
- Requiring generated media for core gameplay.

## Drawbacks

A generic schema may fail to express provider-specific strengths, while a rich schema increases engine and integration complexity. Generated media may also be slow, unavailable, or inconsistent across calls.

## Rationale and alternatives

An engine-owned intermediate descriptor supports interchangeable renderers and keeps generation optional. Alternatives include direct engine-to-provider prompts or letting the narrator invent renderer prompts; both create provider coupling and reduce reproducibility.

## Prior art

[glTF 2.0](https://github.com/KhronosGroup/glTF/blob/main/specification/2.0/Specification.adoc) is a runtime-neutral 3D asset format with scenes, hierarchical nodes, transforms, cameras, geometry, materials, and referenced image/binary assets. It is useful precedent for structured renderer input and asset references, but it is a graphics/asset model rather than a contract for player-visible narrative facts, exits, event order, or hidden-state filtering. MCP [resources](https://modelcontextprotocol.io/specification/2025-11-25/server/resources) provide application-driven contextual data and leave presentation to the host; they do not define a scene schema. Provider image-generation interfaces, such as the [OpenAI image-generation APIs](https://developers.openai.com/api/docs/guides/image-generation), accept provider-specific prompts, input images, and output controls rather than establishing a provider-neutral scene-description standard.

These references support separating canonical, engine-projected scene facts from renderer-specific instructions and keeping generation outside the game engine. They do not establish the exact descriptor fields proposed here, nor did this focused review identify a standardized cross-provider narrative-scene descriptor. Reviewed 2026-09-30.

## Future possibilities

The descriptor could support accessibility outputs, alternate visual styles, scene recaps, and synchronized multimodal experiences without changing game rules.

## Related records

- [ADR 0003: Route Structured Results to Narration and Optional Rendering](../adr/0003-route-structured-results-to-narration-and-rendering.md)
- [ADR 0004: Make Rendering Optional and Pluggable](../adr/0004-make-rendering-optional-and-pluggable.md)
- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)