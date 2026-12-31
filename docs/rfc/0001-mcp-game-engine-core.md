# RFC 0001: MCP Game Engine Core

Status: Implemented  
Author: Project contributors  
Date: 2026-09-29

Implementation evidence: the in-memory Go engine and MCP adapter implement this contract in [engine.go](../../internal/game/engine.go) and [server.go](../../internal/mcpserver/server.go), with engine and MCP integration coverage in their adjacent test files. Rejected results and history carry separate suggested corrections; game-generated tool/resource errors use a JSON envelope with `reason` and optional `suggested_correction` in their MCP error content/message. Committed-action persistence failures identify the action number for client recovery. Validation paths identify typed storyline records; mapping them to source files awaits the package/import design in RFC 0007. Storyline discovery and persistence remain owned by RFCs 0007 and 0006.

## Summary

Define the local-first game's authoritative, modular text-adventure runtime exposed through MCP tools and resources. The current target is a single-player client game with a local game library. A hosted or multiplayer server version is out of scope and may require redesign. This RFC establishes the state and interaction contract without prescribing a specific transport implementation beyond MCP.

## Motivation

The prototype needs a stable core that can run a complete turn-based adventure independently of any particular LLM or rendering capability. Without a precise boundary between game state and clients, tools and resources could disagree about the world, and narrators could accidentally become sources of truth.

## Guide-level explanation

The **game app** is the local game and its MCP server; it is the only place that owns game state. The **MCP server** exposes the game's tools and resources. The **client** is the player's LLM system, which calls those tools and may forget any prior context. The LLM interprets the player's prose and selects a structured command, such as `move(direction: north)`. The game app validates and applies that command, updates state, and returns structured results; it does not parse prose or call another AI model. No game action may rely on the client remembering the authoritative state.

## Reference-level explanation

### Scope

- Define the authoritative state domains and their ownership.
- Specify the responsibilities and result shape of core actions such as `look`, `move`, `interact`, `inventory`, `talk`, and `use_item`.
- Specify read-only resources for current scene state, journal/history, and character sheet.
- Define how player-local stable game IDs identify instances and scope commands, resources, and state isolation.
- Define command validation, turn sequencing, errors, and the relationship between tool results and resources.
- Define how validated storyline content is associated with a game instance without changing the engine authority boundary.

### Initial contract proposal

#### Game identity and state

Each independently mutable run in the local game library is a game instance with a stable, player-local `game_id`, as decided in [ADR 0008](../adr/0008-identify-game-instances-with-stable-ids.md). Every game-scoped MCP tool call must include its target `game_id`, and every game-scoped resource URI or request must identify its target `game_id` explicitly. The engine never infers a game from the MCP connection, conversation, or an implicit active-game selection. A `start_game` operation returns the new ID, and `list_games` lists games in the local library. Missing or unknown local IDs are rejected. Cross-player ownership is outside the current local-only design and must be revisited before a hosted server version.

The local game app is the only authority for the library and its games. `list_games` lists only that local library; cross-player identity and access are not part of this version.

The engine owns a logical state containing the current world and location, entities and NPCs, inventory and character state, quest flags, and rule-related state. This is a domain model, not a commitment to one serialized data structure. The engine exposes read-only, player-appropriate projections of that state through resources; hidden facts and internal rule state are not exposed merely because the narrator can call MCP. Responses for a game identify the state revision they describe so tools and resources can be related to the same committed state.

When a game starts, the engine validates and copies the selected storyline package into that game instance. The copy is immutable for the lifetime of the run: updating or removing the installed source package does not silently change a game already in progress. Validate and stage the copy before creating the game instance; if validation or copying fails, create no game ID or partial library entry and return all detected issues with their source file/record, field or choice, a plain-language explanation, and a suggested fix where possible. Do not expose stack traces or internal exceptions. Package identity, binary format, discovery, and validation details are defined in [RFC 0007](0007-storyline-content-packs-and-discovery.md); save export of the per-game copy is covered by [RFC 0006](0006-save-load-and-replay.md).

#### Commands and turns

The core command surface includes `look`, `move(direction)`, `interact(target_id)`, `inventory`, `talk(target_id, topic)`, and `use_item(item, target_id)`. RFC 0014 adds `answer_puzzle` and `request_puzzle_hint`. `look`, `inventory`, `interact`, and `talk` are read-only. Targets must be visible in the current location; dialogue topics must be available for that target; and an item must be in the player's inventory and have a defined use on the target. A well-formed command that fails these checks returns a rejected game result without changing state. Successful item use applies its declared inventory, journal, and quest-flag effects atomically. Quest flags are engine-owned rule state and are not exposed in player-visible context. The engine does not interpret free-form prose or reveal hidden entities, dialogue, or item-use rules through player-visible context.

MCP tools accept structured arguments only. Read-only operations such as `look` and `inventory` do not change game state. A state-changing command is one synchronous, atomic game operation: the engine validates it, resolves its rules, commits all resulting changes and the action-history entry together in memory, and returns the finished game-state outcome. If the command is rejected, it makes no partial state change. Successful item use applies its declared inventory, journal, and quest-flag effects atomically. Automatic snapshot persistence follows the in-memory commit and does not roll it back. If snapshot persistence fails, the engine reports that the action committed and identifies its action number; it returns the committed result alongside the persistence error where the transport permits. The client must inspect action history or current context before retrying a command whose commit status is uncertain. A conversation, encounter, or other multi-step activity is represented as multiple commands and results, not as one tool call that waits for a sequence of player input. Multimedia generation happens after game-state resolution. The client may offer a setting to wait for media before presenting the completed turn, but this never delays, changes, or rolls back game state; presentation policy is explored in RFCs 0003 and 0005.

#### Results, errors, and resources

The journal is also exposed as a read-only, player-visible resource scoped to the game ID and state revision. It contains only facts the player has learned; it is not a substitute for the numbered action history.

Successful tool invocation returns structured game data, not player-facing prose. Every game result includes `game_id`, `game_version`, `state_revision`, `status`, and the essential `outcome`. Applied state-changing results also report relevant state changes. A well-formed gameplay command that cannot happen returns `status: rejected`, a stable `reason_code`, and a plain-language `reason`, with no state change. When the engine can determine a valid correction, it returns that correction separately as `suggested_correction`; omit it when no useful correction is known. Game-generated tool or resource errors that occur after MCP schema validation return an error envelope with a `reason` and, when known, a separate `suggested_correction`. MCP-library validation errors remain owned by the negotiated MCP implementation. These errors are not in-game outcomes. The optional explanation and amount of change detail are controlled by a game verbosity option such as `low`, `normal`, or `high`; low verbosity is intended to reduce context/token use without omitting the essential outcome, reason, or correction.

Provide a read-only `get_game_context(game_id)` tool that returns only the complete current player-visible game state: current scene and location, visible entities and exits, discovered map, visible puzzles, story-authored spatial relations and available scene perspectives, inventory, character status, and known quest/journal facts needed to act. Unvisited destination names and IDs, puzzle answers, and unrevealed hints are omitted. It excludes hidden facts and internal engine state and does not include action history. The engine separately records completed gameplay commands and their outcomes, including rejected in-game actions, assigning each a monotonically increasing per-game action number starting at 1. `list_game_actions(game_id, from?, to?, all=false)` lists the inclusive numeric range `from` through `to`; unless `all=true` is explicitly supplied, both `from` and `to` are required. `all=true` requests the full history and must never be the default. `from > to` is an invalid-range request error. If a valid range extends past the newest action, return the actions that exist in that range, or an empty list if there are none. `get_game_action(game_id, action_number)` retrieves one selected entry. Current scene, inventory, and character sheet resources are read-only, player-appropriate views scoped to an explicit game ID and state revision.

A well-formed command that is not allowed in the current game state is a normal game result with a clear rejection reason and no state change; malformed arguments, unsupported tool requests, or an unknown game ID are request errors. Error details must not disclose hidden game state. If a state-changing request arrives while another state-changing request for that game is in progress, reject it with a structured conflict result, such as `game_busy`, that explains the action was not run and may be retried after the current action finishes; do not silently reorder it.

Requiring the ID on each operation makes target selection independent of the model's memory or assumptions, at the cost of repeating the ID in tool arguments and resource references. Standard MCP initialization and discovery provide the negotiated protocol version, the MCP server implementation version, and declared tools/resources; the game adds no generic `get_capabilities` tool. The separate game version is returned in game information and game-scoped responses.

The game may store presentation preferences such as text visibility, result verbosity (`low`, `normal`, or `high`), and whether a compatible client should wait for requested media. `media_wait_timeout_seconds` is an optional, nonbinding player preference, not a deadline enforced by the game. New games default it to `0` (unspecified); imported saves preserve their stored value. The player system chooses its actual wait deadline and owns renderer failures, retries, and fallback presentation. These preferences cannot control an arbitrary MCP host or LLM system. Game state is complete before any media wait. For an MCP request handled by the game app, the app returns a clear error and, when the cause is known, a suggested correction; it cannot decide how the client recovers or whether the player sees a fallback. Media failures do not roll back or repeat game actions.

#### Content and compatibility

The engine runs validated storyline packages as data; packages do not execute scripts or arbitrary code. Each game instance contains the immutable, validated storyline copy it started with. MCP server information and the `game_version` returned in game information and game-scoped responses use the same product version. Storyline and save format identifiers describe data compatibility, not separate component releases, as decided in [ADR 0009](../adr/0009-use-semantic-versioning-for-compatibility.md). RFC 0007 defines package representation and import; RFC 0006 defines save compatibility and conversion.

#### Context recovery and concurrent commands

The game app records completed in-game actions and their outcomes. The client may explicitly call `get_game_context(game_id)` whenever it needs current state and may use the separate history operations to inspect prior actions. The game does not guarantee delivery of a response to the client or deduplicate automatic retries made by an MCP host; network delivery and client retry behavior are outside this game contract. If another state-changing command arrives while one is still being processed, the engine rejects the new command with the explanatory `game_busy` result described above.

### Non-goals

- Choosing a particular LLM, MCP client, renderer, or game-content authoring format.
- Defining a hosted or multiplayer server architecture; the current target is a local client game.
- Designing the complete combat, dice, or persistence algorithms; see RFCs 0002 and 0006.
- Making the core dependent on generated images, audio, video, or music.

## Drawbacks

A structured engine contract requires more up-front design than allowing the narrator to improvise game state. Requiring a game ID on each game-scoped operation adds repeated data to tool calls and requires clients to retain the ID. The contract may also constrain future engine implementations unless extension points and versioning are explicit.

## Rationale and alternatives

The engine-first design supports any MCP-capable model and makes outcomes inspectable and testable. Alternatives include letting an LLM maintain state in conversation context or placing game logic in the client; both weaken consistency, portability, and authoritative validation.

## Prior art

The broad idea of exposing an interactive text adventure through MCP already has public precedents:

* [Text Adventure Handler MCP](https://github.com/narrowstacks/text-adventure-handler-mcp) describes an MCP server for interactive adventures with parallel game sessions, dice-based action resolution, persistent SQLite state and history, and dynamic world management. Its documented feature set is a close precedent for managing persistent adventure worlds through MCP. This RFC instead defines a local-first authority and command contract, including explicit game IDs, state revisions, atomic commands, and separate current-state and action-history operations.
* [Liggi/text-adventure](https://github.com/Liggi/text-adventure) describes a Go text adventure that uses MCP tools for world-state mutations. Its README presents an LLM director that interprets player intent and coordinates world changes, with a separate Python world-state service. This is a close precedent for Go, MCP, and mutable text-game worlds; this RFC keeps rules, validation, and state authority in one local game app and treats the model as a client that requests structured actions.

These projects establish prior art for MCP-based text adventures, not for the complete contract proposed here. In the project descriptions reviewed, neither specifies this RFC's particular combination of player-local stable game IDs, revisioned player-visible state, numbered action history, and synchronous atomic commands with a per-game busy response. The contribution is that cohesive contract, not the general concept of an MCP text adventure. This was a focused review of public project documentation, not an exhaustive survey. Reviewed 2026-09-30.

## Unresolved questions

No architectural questions remain in this RFC. Exact JSON field names and mapping to MCP request-error codes are implementation details, provided they preserve the result and range semantics above and do not disclose hidden state.

## Future possibilities

The contract may support alternate clients, campaign modules, multiplayer sessions, and engine implementations, provided they preserve the same authoritative semantics.

## Related records

- [ADR 0002: Accept Structured Commands and Keep Game State Authoritative](../adr/0002-structured-command-input-and-authoritative-game-state.md)
- [ADR 0008: Identify Game Instances with Stable IDs](../adr/0008-identify-game-instances-with-stable-ids.md)
- [RFC 0002: Determinism, Rules Engine, and Anti-Cheat](0002-determinism-rules-engine-and-anti-cheat.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)