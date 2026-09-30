# Identify Game Instances with Stable IDs

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

Players may want multiple independent runs of the same storyline, for example to compare choices and outcomes, continue separate adventures, or export a run for use on another computer. If the engine identifies a game only through an MCP connection or implicit current state, these runs can become difficult to address independently and may accidentally share state.

## Decision Drivers

* Keep the state of each game run isolated from other runs.
* Allow one MCP client to address more than one game run.
* Make a run addressable across requests and reconnections.
* Support comparison, continuation, and portable save workflows.
* Keep identification separate from authentication and authorization.
* Keep a player's local game identity separate from portable save data.

## Considered Options

* Assign each game instance a stable ID and address commands/resources to that instance.
* Keep one implicit active game per MCP connection.
* Use a game ID as both the instance identifier and an access credential.

## Decision Outcome

Chosen option: assign each independently mutable game instance in a player's local game library a unique, stable game ID. Engine commands and resources must be addressable to a specific game instance by this ID, even if a client provides a convenience mechanism for selecting or remembering the active game. Separate comparison runs receive separate IDs, even when they start from the same storyline and initial state.

A game ID is a local identifier, not a secret, permission token, or part of portable save data. Access control, if needed, must be enforced separately. Importing a save creates a new local game instance with a new game ID; any capability to overwrite an existing local game is a separate decision. Save compatibility metadata and import/export behavior are defined by [RFC 0006](../rfc/0006-save-load-and-replay.md). The engine contract for creating and addressing game instances is defined by [RFC 0001](../rfc/0001-mcp-game-engine-core.md).

### Confirmation

The engine must prevent commands for one game ID from reading or mutating another game's state. Clients must be able to distinguish independent game instances, and a game ID alone must not grant access to a game.

## Consequences

* Good, because multiple runs can coexist and be compared without sharing state.
* Good, because tools, resources, and future save workflows can refer to a stable game instance.
* Good, because game identity is independent of an MCP connection's lifetime.
* Bad, because commands and resources need a clear game-selection mechanism and must reject unknown IDs.
* Bad, because ID lifecycle and access control need explicit handling.
* Bad, because IDs do not travel with save files, so imported games receive new local identities and cannot be addressed by their previous IDs.

## Pros and Cons of the Options

### Stable ID per game instance

* Good, because state isolation and run selection are explicit.
* Good, because clients can manage concurrent games and comparison runs.
* Good, because reconnecting to the same player's game library does not inherently lose the identity of a run.
* Bad, because clients must retain or retrieve the ID and the engine must validate it on every operation.

### One implicit active game per MCP connection

* Good, because tool calls can omit a game identifier and may be simpler for small models.
* Bad, because connection lifetime and game lifetime become coupled.
* Bad, because concurrent runs and cross-session continuation are ambiguous.

### ID also acts as an access credential

* Good, because it is simple for a trusted local prototype.
* Bad, because IDs can appear in logs or resources and must not be treated as secrets.
* Bad, because identification and authorization have different requirements.

## More Information

* [RFC 0001: MCP Game Engine Core](../rfc/0001-mcp-game-engine-core.md)
* [RFC 0002: Determinism, Rules Engine, and Anti-Cheat](../rfc/0002-determinism-rules-engine-and-anti-cheat.md)
* [RFC 0006: Save, Load, and Replay](../rfc/0006-save-load-and-replay.md)