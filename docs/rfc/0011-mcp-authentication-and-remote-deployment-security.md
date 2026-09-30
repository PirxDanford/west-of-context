# RFC 0011: MCP Authentication and Remote Deployment Security

Status: Draft  
Author: Project contributors  
Date: 2026-09-30

## Summary

Explore stronger authentication, authorization, and operational security for a future separately deployed West of Context game server reachable over general networks. The current desktop app's local bearer pairing token is not intended to be the identity or authorization system for that service.

## Motivation

The first desktop release runs the game engine and MCP server in one app, binds to loopback by default, and may allow player-approved authenticated LAN access. Its random pairing token is a practical single-player connection credential. If the game server is later split from the desktop app or offered to other players over the internet, a shared bearer token alone will not provide user identity, per-game access control, safe token lifecycle, or operational protections.

## Guide-level explanation

Keep the local app simple for the first release. Before offering a public or hosted service, choose a standard identity and authorization model that can identify the player, restrict access to that player's games, and revoke credentials. Use encrypted transport, protect credentials at rest, and define how abuse, account recovery, deletion, and service incidents are handled.

The service must not trust a client-supplied `game_id` as proof of access. Every operation must check that the authenticated principal is permitted to read or act on that specific game. Local pairing tokens may remain useful for same-machine or LAN connections, but must be scoped, revocable, and clearly separate from remote user credentials.

## Reference-level explanation

### Scope

- Compare standards-based OAuth/OIDC authorization with other viable identity approaches for a hosted MCP server.
- Define user identity, account lifecycle, and authentication for desktop, LAN, and remote clients.
- Define authorization checks for game creation, game access, save import/export, media retrieval, and game deletion.
- Define token audience, scope, expiration, rotation, revocation, device authorization, and recovery behavior.
- Define secure credential storage for the desktop app and secret management for server operators.
- Specify Streamable HTTP protections, including TLS, Origin validation, DNS-rebinding defenses, request limits, and rate limiting.
- Define tenant/data isolation, backups, deletion, audit events, incident response, and operational ownership.
- Preserve local play without an account and avoid placing credentials in game saves, logs, telemetry, or shared setup files.

### Current-release boundary

RFC 0008 owns the first-release local app contract: loopback by default, optional authenticated LAN access, an app-generated pairing token, OS-protected local storage, and explicit token rotation/revocation. Cloud-hosted MCP clients and public remote service access are not first-release requirements. This RFC does not change the game command contract or add remote operation to the current app.

### Candidate approaches

- **OAuth 2.1/OIDC:** Strong interoperability with MCP HTTP authorization and external identity providers; introduces authorization-server setup, redirect flows, metadata discovery, scopes, and account operations.
- **Managed identity provider:** Reduces custom identity code and can provide OAuth/OIDC flows; creates a vendor, cost, availability, and migration dependency.
- **Service-issued device credentials:** A simpler pairing flow may suit a personal server, but needs explicit user identity, revocation, refresh, and per-game access rules before internet exposure.
- **Static shared bearer token:** Suitable only as a tightly controlled local pairing secret; insufficient by itself for a multi-user public service.

No remote approach is selected by this RFC yet.

## Non-goals

- Enabling cloud-hosted clients in the first desktop release.
- Replacing local pairing with OAuth before a hosted service exists.
- Changing authoritative game rules, game IDs, save contents, or MCP game-command semantics.
- Defining multiplayer or shared-game rules; concurrent player access requires a separate gameplay decision.

## Drawbacks

Remote access creates account, privacy, security, availability, support, and incident-response obligations. OAuth improves interoperability but requires more components and client setup. A managed identity provider reduces implementation effort but introduces cost and service dependency. Even strong authentication cannot replace per-game authorization or safe operational practices.

## Rationale and alternatives

A local app can use a revocable local pairing secret without introducing accounts or cloud infrastructure. A hosted service is a different trust boundary: it serves multiple users across untrusted networks and needs identity, per-game authorization, credential lifecycle, and operational controls. Keeping those decisions separate avoids turning a local convenience credential into an underspecified public access mechanism.

The MCP authorization specification recommends OAuth-based authorization for HTTP transports when authorization is implemented. Any selected hosted design should conform to the current MCP authorization and transport security specifications rather than inventing an incompatible browser sign-in flow.

## Unresolved questions

- Is the future product a personal self-hosted server, a centrally hosted single-player service, or both?
- Should identity use a third-party OAuth/OIDC provider, a managed service, or a game-operated account system?
- What account recovery and player-support model is acceptable for a paid commercial game?
- Which client registration flow is required for VS Code Copilot, Claude clients, Cursor, and other intended hosts?
- What authorization scopes and per-game permissions are needed for owners, collaborators, and support staff?
- What is the token lifetime and revocation strategy, including lost devices and compromised credentials?
- Which service regions, data retention limits, backup/deletion guarantees, and incident-response commitments are required?
- Does any hosted service need concurrent access to one game, or must a game remain single-writer?

## Future possibilities

A later implementation proposal may add remote server deployment, account linking, device management, multi-device play, or shared campaigns after the identity, access-control, and operations decisions are resolved.

## Related records

- [ADR 0005: Start as One App with Isolated Command Handlers](../adr/0005-start-as-one-app-with-isolated-command-handlers.md)
- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0004: MCP Behavior and Telemetry](0004-mcp-behavior-and-telemetry.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0008: Game Application Shell and Player Interface](0008-game-application-shell-and-player-interface.md)
- [RFC 0009: Player-Facing App Telemetry](0009-player-facing-app-telemetry.md)
