# RFC 0003: Player-System Interpretation and Presentation

Status: Implemented  
Author: Project contributors  
Date: 2026-09-29

Implementation evidence: the Go game returns structured canonical action results and separate corrections in [engine.go](../../internal/game/engine.go), serialized as MCP error envelopes by [tool_error.go](../../internal/game/tool_error.go) and [server.go](../../internal/mcpserver/server.go). Story-authored presentation profiles can be selected by `start_game`, are included in player-visible context/scene data, and transition on successful authored events. Client-created image/audio accepted by the native app is stored by [presentation_media.go](../../internal/game/presentation_media.go) in save format 1.0.0 and can be enumerated/retrieved through `list_game_media` and `get_game_media`; save/load coverage is in [save.go](../../internal/game/save.go), [engine_test.go](../../internal/game/engine_test.go), and [server_test.go](../../internal/mcpserver/server_test.go). No LLM narrator is embedded or enforced; narration remains optional player-system behavior.

## Summary

Define an optional narrator role that a player's MCP-capable system may implement. The narrator is not an MCP protocol role or a component controlled by the game. This RFC describes desired behavior for compatible player systems and the boundary between MCP results and optional narration/rendering.

## Motivation

The game app returns structured tool results and resources. The connected player system decides whether to pass them to a model, show them directly, transform them, or ignore them. The game cannot require that system to narrate an outcome or follow a prompt. A player system may use an LLM for natural-language interaction and expressive prose, but conversation context and generated text are not authoritative game state.

## Guide-level explanation

The **player system** is the MCP client and surrounding application that receives tool results and resources. It decides what to show the player and what to send to any model. A player system may implement a **narrator**: an optional behavior, often performed by an LLM, that interprets player language into structured tool calls and presents returned results in natural language. MCP does not require this behavior, and the game app cannot enforce it. A client may instead expose tools directly, display structured results, or use another interaction design. The game app receives only structured MCP requests; it does not receive or know the player's original prompt to the player system, and its action history contains tool calls rather than that prompt.

The engine receives structured commands rather than player prose; it validates and resolves them without parsing natural language or calling an AI model. It remains authoritative over game state and outcomes, but cannot ensure that a player system calls the right tool, asks for clarification, or accurately presents the result. The game should make tool schemas, player-visible current context, and valid choices clear where available. Every game-side rejection or request error must state a `reason` and include a separate `suggested_correction` when the cause is known. The player system decides how to respond; the game cannot recover the player's conversation. If a narrator is used, it must preserve `status`, `outcome`, and actual `changes`, along with any applicable `reason` and `suggested_correction`. It need not read technical identifiers or revisions aloud. It may shorten explanations and add non-canonical stylistic flourishes, but must not contradict authoritative facts or imply a different outcome.

Presentation is not limited to text. A player system may present a scene as direct text, audiobook-style speech, still images, video, audio, or a combination, and may generate that media itself. A compatible player system should have access to rich, modality-neutral scene information: as much relevant player-visible detail as the game can provide about setting, mood, entities, actions, and their order, without exposing hidden game facts or making generated presentation authoritative. Exact descriptor shape and modality-specific projections belong to RFC 0005.

The game app displays media supplied by the player system, whether generated there or elsewhere. Media accepted by the game app is stored in the game save and associated with the game session and scene/action for replay. Media that remains only in an external player system is outside that recording. The `list_game_media` and `get_game_media` tools expose the ordered saved artifacts; save format, validation limits, and compatibility are defined in RFC 0006.

A presentation profile is authored in the story file. Profiles use the standard fields `narration_intensity`, `voice_style`, and `visual_style`; the story author defines the bounded values available for each field. A profile may also contain optional freeform `author_guidance` up to 2 KiB of UTF-8 text. This text is untrusted presentation guidance, not executable instructions or canon; it is included at the author's risk and the player system may ignore it. A story may fix one profile, let the player choose one when starting, or define profile changes tied to explicit story events through stable story-authored event IDs, such as a change of protagonist or viewpoint. The active profile is returned with player-visible game context and scene data as provider-neutral guidance for the player system to pass to its LLM or renderer. It changes the description of the same authored events; it does not branch the story, change event order or outcomes, or mutate game state. A narrator may add non-canonical stylistic flourishes, provided they do not contradict authoritative facts or imply a different outcome. Details that must be canon must come from the story or engine. The player system may ignore the profile, and the game cannot enforce it. Exact serialization belongs to RFC 0007; save representation belongs to RFC 0006.

If rendering is requested, a separate renderer should consume an engine-generated scene description derived from authoritative state, not narrator prose as the source of truth. The game app may return presentation preferences, such as text visibility/detail, as hints for a compatible client, not controls over an arbitrary MCP host. Game state is committed before any media wait. The player system chooses its own wait deadline and owns renderer failures, retries, and text fallback. The game can only return an error and a suggested correction for an MCP request it receives, when it can identify one. Media failure cannot undo or repeat a committed game action.

### Terms and guarantees

- **Game app/server:** owns game state and rules, validates structured commands, and returns MCP results.
- **Player system:** the client-side MCP host/application, connected model or models, and user interface; it decides what to do with MCP results and what to present.
- **Narrator:** optional behavior within a player system, not a server, protocol capability, or guaranteed software component.
- **Renderer:** optional presentation behavior that consumes engine-derived scene data and cannot change game state.

The game app can guarantee only its own protocol behavior and returned data. It cannot guarantee that a client invokes an LLM, follows narration guidance, honors presentation preferences, shows an outcome, or forwards results unchanged. This RFC's narrator guidance applies only when a player system chooses to implement that role.

## Reference-level explanation

### Scope

- Describe the boundary between game-app guarantees and optional player-system behavior.
- Specify a desired tool-use and result-presentation flow for clients that implement a narrator.
- Identify which engine-result facts a compatible narrator should preserve and what modality-neutral scene information the player system needs for rich presentation.
- Describe how client-produced media may be sent to the game app for display and associated with a recordable/replayable session.
- Describe client-side presentation choices for showing results immediately or waiting for requested media.
- Describe how a compatible narrator may apply game-provided text visibility/detail preferences when the host allows it.
- Define canonical result facts and corrective error messages returned by the game; client-side recovery and conversation continuity are outside the game contract.
- Describe how narration tone and style may vary without changing game semantics.
- Consider story-defined presentation profiles for narration intensity, voice, and visual style without changing canonical events or outcomes.

### Non-goals

- Requiring a particular model, prompt framework, hosted service, or client application.
- Moving state, rules, or action authorization into the LLM.
- Defining MCP diagnostics and operational telemetry; see RFC 0004.

## Drawbacks

Different player systems may interpret input and present the same result differently, or may not implement a narrator at all. Guidance in this RFC cannot prevent a client from omitting or misrepresenting a result; the engine can only keep its own state authoritative and make its returned facts clear.

## Rationale and alternatives

Treating narration as an optional player-system behavior avoids implying that the MCP server controls a model or the user interface. Keeping the engine responsible only for structured commands and authoritative results makes model substitution possible and game semantics stable. Alternatives include embedding an LLM in the engine or treating the model's conversation as the save state; these couple gameplay to model behavior and context retention.

## Prior art

* The [MCP tools specification](https://modelcontextprotocol.io/specification/2025-11-25/server/tools) defines the protocol round-trip: clients discover tool schemas, a model selects a call, the client invokes the server, and the result returns to the model. Results may contain structured content and schemas; execution failures are distinct from protocol errors. The specification leaves the user-interaction pattern to the host and recommends that clients validate results before forwarding them to a model. This supports the client/engine boundary in this RFC, but does not prescribe how a game narrator preserves canon, handles ambiguity, or phrases outcomes.
* Anthropic's [tool-use documentation](https://platform.claude.com/docs/en/agents-and-tools/tool-use/overview) describes the same client-side cycle for its API: the model emits a structured tool request, the application executes it, and the tool result is supplied on a subsequent model turn. It notes that when required parameters are missing, models may ask for them or infer a value, and that this behavior is not guaranteed. Its [agent-design guidance](https://www.anthropic.com/engineering/building-effective-agents) recommends grounding agent progress in tool/environment feedback and keeping tool interfaces simple and well documented. These are useful implementation patterns, not model-independent guarantees or a decision for this game's clarification policy.
* [Inform 7's interactive-fiction model](https://ganelson.github.io/inform/if-module/index.html) separates a runtime command-parser feature from its action feature. Its [action model](https://ganelson.github.io/inform/if-module/4-ap.html) represents an actor's impulse as a typed action, while its [parser model](https://ganelson.github.io/inform/if-module/5-pp.html) compiles command grammars for interpreting player text. This is established prior art for turning player commands into world actions and resolving them through authored rules. The boundary differs here: a replaceable client-side model interprets free-form language, while the engine receives structured commands and remains authoritative.

Together these sources establish prior art for model-mediated tool calls and parser-driven interactive-fiction actions. They do not make narrator behavior enforceable by an MCP server. The game can provide structured results, useful ambiguity context, and best-effort correction hints; how a client uses them remains outside the game contract. This was a focused review of public specifications and documentation, not an exhaustive survey. Reviewed 2026-09-30.

## Unresolved questions

The product decisions in this RFC are settled. RFC 0007 defines the exact story-file serialization for profiles and stable event-ID transitions; RFC 0006 defines their save representation. Both must preserve the bounded fields and 2 KiB `author_guidance` limit above.

## Future possibilities

The same client contract could support voice interfaces, accessibility-focused narration, multiple narrators, or direct non-LLM clients.

## Related records

- [ADR 0003: Route Structured Results to Narration and Optional Rendering](../adr/0003-route-structured-results-to-narration-and-rendering.md)
- [ADR 0002: Accept Structured Commands and Keep Game State Authoritative](../adr/0002-structured-command-input-and-authoritative-game-state.md)
- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0004: MCP Behavior and Telemetry](0004-mcp-behavior-and-telemetry.md)
- [RFC 0005: Scene Descriptor Schema and Rendering Pipeline](0005-scene-descriptor-schema-and-rendering-pipeline.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)