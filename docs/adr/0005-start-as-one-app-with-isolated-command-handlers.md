# Start as One App with Isolated Command Handlers

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

The initial product is a local client game with a local game library, not a remotely hosted multiplayer game. It needs an MCP server adapter, an authoritative game engine, and player-facing interaction on the player's computer. Deploying each part as a separate application from the start would add operational and integration work before there is a demonstrated need. At the same time, coupling game behavior directly to MCP request handling would make it harder to add other connectors later, and MCP requests must not be trusted just because they arrive through the intended interface. A future hosted or multiplayer version may require a separate architecture decision.

## Decision Drivers

* Keep the initial local client game straightforward to build, run, and debug.
* Keep authoritative game rules and state on the server.
* Treat every MCP command as external input that requires validation.
* Keep protocol-specific code separate from command behavior so other connectors can reuse it.
* Preserve the option to split deployment units later without redesigning game commands.

## Considered Options

* Deploy one application initially, with an MCP adapter that routes requests through dedicated command handlers.
* Deploy the MCP server and game engine as separate applications from the start.
* Put command behavior directly in MCP request-handling code and split it later if needed.

## Decision Outcome

Chosen option: deploy one local application initially, containing the MCP server adapter and authoritative game engine for the player's local game library. This decision does not define a hosted server or multiplayer architecture. Treat all commands received through MCP as external input: parse and validate them, check that the requested action is allowed, and route them through dedicated command handlers before they can change game state. MCP request-handling code must not directly mutate authoritative state.

Keep command handlers independent of MCP transport types where practical. Future connectors may translate their requests into the same application-level commands and invoke the same handlers. Any new connector must preserve the same validation and authorization rules; it does not gain trusted access to game state. This decision does not require the player-facing narrator or optional rendering integrations to be part of the game application.

### Confirmation

The application should have an explicit boundary between MCP request handling, command validation/dispatch, and game-state mutation. A later deployment split should be possible without changing command semantics or weakening validation.

## Consequences

* Good, because one deployable unit keeps the prototype operationally simple.
* Good, because dedicated handlers make command behavior easier to test without MCP transport setup.
* Good, because other connectors can reuse command behavior while the game engine remains authoritative.
* Good, because treating MCP calls as external input makes validation part of the command boundary.
* Bad, because a single application still needs clear internal module boundaries to avoid protocol and domain logic becoming entangled.
* Bad, because future separately deployed connectors will need explicit API, authentication, and failure-handling contracts.

## Pros and Cons of the Options

### One application with isolated command handlers

* Good, because it minimizes deployment and coordination overhead for the prototype.
* Good, because handlers form a stable application boundary for future connectors.
* Good, because tests can exercise command validation and effects independently of MCP.
* Bad, because separation depends on maintaining internal boundaries in one codebase and process.

### Separate MCP server and game engine applications immediately

* Good, because the deployment and process boundary is explicit from the beginning.
* Good, because either part can be scaled or released independently.
* Bad, because it adds network, deployment, and compatibility concerns before they are needed.
* Bad, because it does not by itself make MCP input safer or command behavior reusable.

### Put command behavior directly in MCP request handlers

* Good, because it may be quick for a throwaway prototype.
* Bad, because game rules become coupled to MCP request and response details.
* Bad, because alternative connectors would duplicate behavior or depend on MCP-specific internals.
* Bad, because validation boundaries become harder to audit and test.

## More Information

* [ADR 0002: Accept Structured Commands and Keep Game State Authoritative](0002-structured-command-input-and-authoritative-game-state.md)
* [RFC 0001: MCP Game Engine Core](../rfc/0001-mcp-game-engine-core.md)
* [RFC 0003: Player-System Interpretation and Presentation](../rfc/0003-narration-layer-and-llm-agnostic-player-interface.md)