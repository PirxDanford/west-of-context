# Make Rendering Optional and Pluggable

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

Image, video, audio, and music generation can enrich a text adventure, but external rendering systems vary in availability, capability, latency, and output. The game needs a core experience that remains complete without those systems and a stable way to connect player-selected renderers.

## Decision Drivers

* Keep text-only play fully functional.
* Avoid making a specific generation provider part of the game engine's required runtime.
* Allow rendering tools to be added, removed, or replaced independently.
* Prevent generated media from changing authoritative game state.

## Considered Options

* Make rendering an optional layer consuming an engine-generated scene descriptor.
* Require one renderer as part of the core game experience.
* Have each renderer infer the scene directly from free-form narration.

## Decision Outcome

Chosen option: rendering is an optional, pluggable layer. The engine may expose a structured scene descriptor for independent MCP rendering servers. Media output is presentation-only and cannot mutate game state or block core actions. The descriptor schema, modality-specific contracts, and failure behavior remain open for [RFC 0005](../rfc/0005-scene-descriptor-schema-and-rendering-pipeline.md).

### Confirmation

Confirmed: RFC 0005 preserves a useful text-only experience and keeps renderer output separate from authoritative state and core actions. The exact descriptor schema and renderer-agnostic integration contract remain open for RFC 0005 and do not block this architectural decision.

### Product-specific clarification

The game executable does not include a media generator. A player-side client creates optional media and sends images or audio to the game over MCP. The executable validates image/audio inputs, associates accepted media with the requested current game revision, displays or plays it, and stores it in the save for ordered replay. SVG is rasterized to PNG before storage; audio stop events are also recorded. If no media is sent, the text game remains complete. Prompts and AI-generated text remain in the external player system and are not saved.

## Consequences

* Good, because the core game works for players without rendering tools.
* Good, because renderers can evolve independently and be chosen by the player.
* Good, because the engine can provide consistent scene facts to multiple modalities.
* Bad, because an intermediate descriptor may not expose every renderer-specific feature.
* Bad, because integrations need policies for latency, caching, errors, and asset association.

## Pros and Cons of the Options

### Optional rendering over a structured descriptor

* Good, because it preserves a complete text-only game and supports substitution.
* Good, because the engine controls canonical scene facts.
* Bad, because a generic contract requires careful versioning and extension design.

### Required renderer in the core

* Good, because every player receives a uniform multimodal experience.
* Bad, because renderer availability and cost become prerequisites for play.
* Bad, because the engine becomes coupled to a provider or rendering runtime.

### Renderers infer scenes from narration

* Good, because no shared descriptor needs to be designed.
* Bad, because prose may omit, embellish, or contradict canonical scene facts.
* Bad, because renderer results become less reproducible and harder to compare.

## More Information

* [ADR 0003: Route Structured Results to Narration and Optional Rendering](0003-route-structured-results-to-narration-and-rendering.md)
* [RFC 0005: Scene Descriptor Schema and Rendering Pipeline](../rfc/0005-scene-descriptor-schema-and-rendering-pipeline.md)