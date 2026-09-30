# Route Structured Results to Narration and Optional Rendering

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

After the engine resolves a structured command, its result must be presented to the player. A client-side LLM can turn authoritative facts into natural prose, while an optional graphics or media generator can use scene information to create custom presentation. If renderers receive only narrator-written prose, they may inherit its omissions or embellishments; if either presentation path can change game state, the engine loses its authority. The project needs a clear output boundary that supports both text-only play and optional rendering.

## Decision Drivers

* Preserve engine results as the canonical account of action outcomes.
* Let a replaceable client-side narrator present those results in readable prose.
* Let an optional renderer consume engine-derived scene information rather than treating narration as game state.
* Keep rendering from changing or blocking authoritative game actions.
* Allow text-only play when no rendering integration is available.

## Considered Options

* Return structured engine results for narration and provide an engine-generated scene descriptor to optional renderers.
* Use narrator-generated prose as the sole input to graphics and media generators.
* Require a renderer to produce the player's presentation as part of every engine action.

## Decision Outcome

Chosen option: the engine returns a structured result containing the authoritative outcome of each command. The player-side narration layer may turn that result into prose, but must preserve its canonical facts and outcome. When rendering is requested, the engine provides a scene descriptor derived from authoritative world state; a separate renderer may use it to generate images, video, audio, or other media. The renderer consumes scene information, not narrator prose as the source of truth, and its output is presentation only: it cannot mutate game state or change the command outcome. Narration remains sufficient for play when rendering is absent. The optionality and pluggability boundary is covered by [ADR 0004](0004-make-rendering-optional-and-pluggable.md); the narration and scene-descriptor details remain open in [RFC 0003](../rfc/0003-narration-layer-and-llm-agnostic-player-interface.md) and [RFC 0005](../rfc/0005-scene-descriptor-schema-and-rendering-pipeline.md).

### Confirmation

Confirmed: RFCs 0003 and 0005 use engine-owned facts for narration and rendering, preserve the resolved outcome in narration, and keep renderer output outside authoritative state. Exact result fields, descriptor schema, media formats, and presentation timing remain RFC details.

### Product-specific clarification

For the initial West of Context app, image creation belongs to the player-side client, not the Go game binary. The client reads current player-visible game context, creates an image, and sends the resulting PNG or JPEG to the native app through `display_game_image`. The game validates the image and matching `game_id`/`state_revision`, then displays it without generating, editing, or transforming the artwork. This does not change the engine's authority over game state or outcomes.

## Consequences

* Good, because narration and rendering can present the same authoritative game state through different modalities.
* Good, because player-facing prose can change models or style without changing game outcomes.
* Good, because renderers can be added independently and receive stable scene facts.
* Good, because the game remains playable without generated media.
* Bad, because the engine must maintain both a useful action result and enough scene information for renderers.
* Bad, because generated media and narration may differ in style or detail even when based on the same state.
* Bad, because asynchronous renderer latency and unavailable media need a clear presentation policy.

## Pros and Cons of the Options

### Structured result for narration and engine-generated scene descriptor for rendering

* Good, because both outputs derive from canonical game state.
* Good, because renderers do not have to infer visual facts from embellished prose.
* Good, because narration and rendering remain independently replaceable.
* Bad, because result and descriptor contracts need versioning and clear ownership.

### Narrator prose is the sole renderer input

* Good, because it avoids designing a separate scene descriptor initially.
* Bad, because prose may omit or embellish facts needed for consistent media.
* Bad, because changes in narration style can unexpectedly change rendered scenes.

### Rendering is required for every action

* Good, because every player would receive a uniform multimodal presentation.
* Bad, because renderer availability and latency become prerequisites for play.
* Bad, because media generation becomes coupled to the core turn flow.

## More Information

* [ADR 0002: Accept Structured Commands and Keep Game State Authoritative](0002-structured-command-input-and-authoritative-game-state.md)
* [ADR 0004: Make Rendering Optional and Pluggable](0004-make-rendering-optional-and-pluggable.md)
* [RFC 0003: Player-System Interpretation and Presentation](../rfc/0003-narration-layer-and-llm-agnostic-player-interface.md)
* [RFC 0005: Scene Descriptor Schema and Rendering Pipeline](../rfc/0005-scene-descriptor-schema-and-rendering-pipeline.md)