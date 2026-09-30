# Accept Structured Commands and Keep Game State Authoritative

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

The game is played through an MCP-capable client, which may use an LLM to interpret the player's free-form prose. The game application itself is not another AI agent: it receives explicit, structured commands such as `move(direction: north)`, not raw prose to interpret. If the game server also parsed prose or called an AI model, it would duplicate the client's interpretation role and couple game behavior to a model. The engine must own state and consequential outcomes so client-side interpretation cannot change what happened.

## Decision Drivers

* Keep game state independent of model identity, context limits, and provider availability.
* Make actions and outcomes validatable and testable by the game engine.
* Keep natural-language interpretation in the MCP client and game behavior in the server.
* Avoid implementing a general-purpose prose parser or embedding an AI model in the game application.
* Allow narration and rendering integrations to be replaced without changing game semantics.
* Provide a foundation for save/load and replay.

## Considered Options

* Keep authoritative state and resolve consequential rules in the MCP game engine; accept structured commands from the client.
* Have the game server parse free-form player prose or call an AI model to interpret it.
* Let the LLM maintain the world and decide outcomes in conversation context.
* Split authority between the MCP client and server.

## Decision Outcome

Chosen option: the MCP game engine owns authoritative world, inventory, NPC, map, quest, and character state. Its MCP tools accept fixed, structured commands and arguments; the game application does not parse free-form prose or call an AI model. The MCP client, typically using an LLM, interprets the player's prose and chooses a command such as `move(direction: north)` or `talk(npc: innkeeper, topic: missing map)`. The engine validates that command, applies the game rules, commits any state change, and returns structured results. The client may present those results, but it cannot authoritatively mutate state or change the outcome. The engine is a focused game-state and rules service, not a general-purpose natural-language parser or parser-driven adventure runtime. Exact tool schemas, state representation, rule algorithms, randomness policy, and replay guarantees remain open for [RFC 0001](../rfc/0001-mcp-game-engine-core.md), [RFC 0002](../rfc/0002-determinism-rules-engine-and-anti-cheat.md), and [RFC 0006](../rfc/0006-save-load-and-replay.md).

### Confirmation

Confirmed: RFCs 0001–0003 place prose interpretation in the MCP client and define the game application as receiving structured commands. Those RFCs may continue to resolve schemas, interaction flow, and rule details without reopening this authority boundary.

## Consequences

* Good, because switching models or clients does not transfer authority over the game world.
* Good, because consequential outcomes can be validated and recorded by the engine.
* Good, because the game server stays independent of AI providers and arbitrary prose parsing.
* Good, because the same authoritative result can support narration and optional rendering.
* Bad, because the client-side LLM may misunderstand prose or select the wrong structured command; the engine must reject invalid actions clearly.
* Bad, because engine implementation and content must encode rules that a free-form narrator could otherwise improvise.
* Bad, because engine API and state evolution require compatibility and migration policies.

## Pros and Cons of the Options

### Engine owns state and outcomes

* Good, because it provides one authoritative source of truth.
* Good, because it enables testing, auditing, and model-agnostic play.
* Good, because the server handles explicit structured commands without needing its own AI model or prose parser.
* Bad, because rules and actions need explicit structured representations, and the client must map player language to them.

### Game server parses prose or calls an AI model

* Good, because a client could send natural-language requests without interpreting them first.
* Bad, because it duplicates the MCP client's LLM role and adds a model dependency to the game server.
* Bad, because natural-language interpretation becomes harder to test and may vary independently of game rules.

### LLM owns state and outcomes

* Good, because it is quick to prototype and naturally flexible.
* Bad, because context loss and model variance can change the state or outcome.
* Bad, because the game cannot reliably distinguish narrated claims from committed results.

### Split authority between client and server

* Good, because clients could implement local optimizations.
* Bad, because conflicting state ownership creates synchronization and trust problems.

## More Information

* [RFC 0001: MCP Game Engine Core](../rfc/0001-mcp-game-engine-core.md)
* [RFC 0002: Determinism, Rules Engine, and Anti-Cheat](../rfc/0002-determinism-rules-engine-and-anti-cheat.md)
* [RFC 0006: Save, Load, and Replay](../rfc/0006-save-load-and-replay.md)