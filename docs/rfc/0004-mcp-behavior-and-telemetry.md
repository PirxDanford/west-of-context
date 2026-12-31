# RFC 0004: MCP Behavior and Telemetry

Status: Implemented  
Author: Project contributors  
Date: 2026-09-30

Implementation evidence: the MCP server explicitly disables the SDK's historical default logging capability in [server.go](../../internal/mcpserver/server.go), and the integration test in [server_test.go](../../internal/mcpserver/server_test.go) verifies that it is absent from negotiated capabilities. Startup, fatal process, and GUI-mode MCP termination errors are written to standard error in [main.go](../../cmd/west-of-context/main.go). The app has no request telemetry store or exporter; game actions remain in the separate authoritative history and saves.

## Summary

Define MCP diagnostic behavior for the local game app and set the boundary around telemetry. The app does not collect operational telemetry in this version. Keep process diagnostics, authoritative game history, and voluntary player feedback distinct.

## Motivation

The engine records completed game actions and saves them as part of the game. That history explains what happened in a run; it is not a record of every MCP request, connection problem, or server performance issue. The MCP server currently normalizes tool errors and writes startup/process errors to standard error, but does not collect general request telemetry.

Players and developers need enough information to diagnose process and connection failures without turning conversation contents or game state into analytics data. The current MCP specification deprecates protocol-level logging and recommends standard error for stdio diagnostics or OpenTelemetry for structured observability. The app needs a clear boundary between those diagnostics and telemetry, which remains disabled.

## Guide-level explanation

There are four separate kinds of information:

- **Process diagnostics** are operational warnings and errors written to standard error. Under stdio, standard output is reserved for MCP protocol messages.
- **Operational telemetry** would measure MCP request patterns or performance, such as request counts, duration, and error categories. The app collects none by default in this version.
- **Game action history** is the engine-owned record of applied and rejected game actions. It is part of the authoritative game record and save format, as defined by RFCs 0001 and 0006.
- **Player feedback** is a voluntary report from a player or client author about their experience. It is not collected automatically by the MCP protocol.

The game app receives structured MCP requests, not the player's original prompt to an external model. It does not need to retain model-generated answers, prompts, or raw tool payloads to measure whether the MCP service is working.

## Reference-level explanation

### Scope

- Define the distinction between process diagnostics, operational telemetry, saved game history, and voluntary experience feedback.
- Preserve the negotiated MCP lifecycle, method semantics, tool/resource contracts, and game error behavior defined in RFC 0001.
- Do not advertise or use MCP's deprecated server `logging` capability in new behavior; write process diagnostics to standard error.
- Collect no operational telemetry by default. Any future telemetry requires a separate decision and explicit user opt-in.
- Keep telemetry separate from saves and game history. Never collect prompts, model answers, raw tool arguments/results, story prose, media bytes, filesystem paths, or stable player/game identifiers.
- Keep qualitative player/client feedback out of automatic telemetry. Feedback is sent only when a player or client author chooses to submit it through an external project channel.

### MCP behavior and diagnostics

The server continues to follow the protocol version, capabilities, and request/response behavior negotiated with its client. Game action results, rejected in-game actions, and request/tool errors retain the separate semantics and correction fields defined by RFCs 0001 and 0003. This RFC does not introduce alternate error handling.

The MCP 2026-07-28 specification deprecates server-to-client logging. New implementations SHOULD NOT adopt it. This server does not advertise that capability and does not invent a private JSON-RPC logging method. Under stdio transport, startup and process diagnostics are written to standard error; standard output remains reserved for valid MCP messages. Gameplay rejections and tool errors are returned through the existing structured result/error contracts rather than duplicated as telemetry.

### Operational telemetry

The app collects no per-request metrics or operational telemetry in this version. If telemetry is proposed later, it should describe service behavior rather than request contents. Candidate measurements include MCP method or tool name, success/error category, and elapsed duration. Client/server protocol and implementation versions may be recorded when available and useful for diagnosing compatibility.

Telemetry must not contain the player's original prompt, external model answer, raw request arguments, raw result content, story prose, media bytes, local filesystem paths, or a stable player identifier. Game IDs and action numbers are not needed for aggregate service health and should not be included in default telemetry. Detailed game outcomes remain in the authoritative action history instead.

Any future telemetry requires explicit user opt-in, remains local and in memory for the current process, and is neither uploaded nor persisted in game saves. Durable collection, export, or deletion features require a separate decision. OpenTelemetry RPC semantic conventions may inform names for method, duration, and error class, but do not require adding an OpenTelemetry dependency.

### Player/client experience feedback

A voluntary feedback report is separate from telemetry. The app does not collect or transmit feedback automatically. A player or client author may choose to submit a report through an external project channel; prompts, conversation transcripts, saves, and media are not attached by the app.

### Current implementation boundary

The shared MCP tool wrapper currently maps handler errors to the game's structured tool-error format. Gameplay actions are separately recorded by the engine and persisted in saves. The native UI displays the latest game outcome; it is not a general MCP request log. CLI startup and fatal process errors are written to standard error. The server explicitly disables the SDK's historical default MCP logging capability. There is no per-request metrics store or telemetry exporter.

## Non-goals

- Measuring, ranking, or certifying the capability of particular models or MCP clients.
- Saving player prompts or external model answers; see RFCs 0003 and 0006.
- Replacing the authoritative action history with logs or telemetry.
- Changing game rules, action semantics, or the structured error contract.
- Adding remote analytics, accounts, or a hosted telemetry service as a prerequisite for local play.

## Drawbacks

Even metadata-only telemetry can reveal usage patterns, while detailed diagnostics can accidentally expose story or player information. Avoiding payload capture reduces privacy risk but can make some failures harder to reproduce. Supporting persistent or exported diagnostics would add retention, deletion, and support obligations.

## Rationale and alternatives

Keeping gameplay history separate from process diagnostics preserves the save as an authoritative record while allowing MCP failures to be diagnosed independently. Stderr is the standard local diagnostic channel for stdio servers. OpenTelemetry provides optional vocabulary and export conventions, but a dependency or remote collector is not necessary for this local-first application.

Alternatives include logging every request and response, storing all diagnostics inside game saves, or uploading usage automatically. These approaches increase sensitive-data exposure and couple service observability to game persistence; they are not recommended.

## Prior art

The [MCP 2026-07-28 logging specification](https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/logging) deprecates server-to-client log notifications and recommends stderr for stdio diagnostics or OpenTelemetry for structured observability. [SEP-2577](https://modelcontextprotocol.io/seps/2577-deprecate-roots-sampling-and-logging) explains that logging is being deprecated because it duplicates mature logging/observability infrastructure. The [MCP lifecycle specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/lifecycle) defines protocol-version and capability negotiation.

[OpenTelemetry RPC semantic conventions](https://opentelemetry.io/docs/specs/semconv/rpc/rpc-spans/) provide optional, low-cardinality vocabulary for request method, duration, status, and error class. They are telemetry conventions rather than MCP requirements and do not imply that requests or payloads should be retained. Reviewed 2026-09-30.

## Future possibilities

If future operational telemetry is justified, propose it separately, require explicit user opt-in, and keep it local and ephemeral by default. Hosted or multiplayer sessions would require a new decision covering access controls, retention, and remote collection.

## Related records

- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0003: Player-System Interpretation and Presentation](0003-narration-layer-and-llm-agnostic-player-interface.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0009: Player-Reviewed Diagnostic Reports](0009-player-facing-app-telemetry.md)