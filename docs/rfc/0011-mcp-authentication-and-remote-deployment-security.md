# RFC 0011: MCP Security Best Practices

Status: Implemented

Author: Project contributors  
Date: 2026-09-30

Implementation evidence: address admission, HTTP transport protections, and request limits are implemented in [admission.go](../../internal/mcptransport/admission.go), [http.go](../../internal/mcptransport/http.go), and [http.go](../../internal/mcpserver/http.go). [bridge.go](../../internal/localbridge/bridge.go) and [lock.go](../../internal/librarylock/lock.go) coordinate stdio and exclusive library ownership. Automated tests cover authentication, origin and peer validation, admission and takeover, protocol negotiation, bridge authorization, local path restrictions, and the Windows bridge ACL. They include a separate stdio process, exact maximum-size image and audio inputs (including the HTTP save/load round trip), and opt-in `WOC_TEST_MAX_PAYLOAD=1` tests that exercise an exactly 128 MiB save over HTTP and the stdio bridge and reject a save one byte over the limit. `go test ./...`, `go vet ./...`, and the race-enabled tests for the transport, server, bridge, and library-lock packages pass. Packaged-platform validation, native credential-store checks, accessibility, and the external MCP-client version matrix are release gates under [RFC 0012](0012-desktop-platform-support-and-release-validation.md), not prerequisites for this RFC's implementation status.

## Summary

Define security expectations for the MCP server used by West of Context, including one approved source address at a time and a loopback-only network listener by default. A client may play multiple independent games; the address rule does not limit the player's game library.

The address rule is a practical access policy, not verified host identity or a guarantee that only one client is using the app. Internet and untrusted-network exposure remain out of scope.

## Motivation

The desktop application starts an MCP server that can read and change games, access saved media, and perform local operations on the player's behalf. Its single window and shared library make simultaneous use by unrelated hosts confusing and potentially unsafe. A connection credential is therefore not merely a way to discover the game: it grants access to the player's local application.

The HTTP server uses a local pairing token and defaults to loopback. The same token can be copied into more than one client configuration; it does not identify a particular host. Address admission is an additional player-controlled policy, not a security guarantee that the token belongs to one client.

## Guide-level explanation

The player runs the game and connects an MCP client, such as a local AI application. That client may start or resume multiple games, but every game command still names its target `game_id`. If the connection is interrupted, it can reconnect without losing games or repeating an uncertain action.

After startup, the first authenticated local request selects its source address without a prompt. The first authenticated nonlocal request requires player approval. A request from a different address requires player approval to take over, regardless of whether a client at the previous address is still connected. The approved address remains selected until the app restarts, the player explicitly releases or revokes access, or a takeover is approved. A reconnect from that address does not require another approval.

The app does not track whether a client is connected or expire access after inactivity. Two clients using the same address cannot be distinguished, and a client switching between IPv4 and IPv6 may need approval again. Address changes are not proof of a different host. The app explains the policy and its limitations without exposing credentials.

The desktop app can own the library while a local stdio client uses a protected local bridge to it, including for story import and removal. If the desktop app is not running, a stdio process can own the library itself. HTTP clients cannot use the bridge to access stdio-only tools.

## Reference-level explanation

### Scope

- Define address-based admission, reconnection, handover, and revocation, including their limitations.
- Apply MCP transport and authorization guidance to the existing desktop HTTP and headless stdio modes.
- Protect local game data, credentials, and local filesystem operations when processing MCP requests.
- Define verification requirements and leave future encrypted LAN, internet, and verified multi-host designs explicit.

### Address admission and game boundaries

- Authenticate every applicable HTTP request with the pairing credential before admission. An admitted client may address multiple games by their explicit `game_id`; a game ID is a routing identifier, not authentication or proof of ownership.
- Select at most one approved source address per running desktop app. The first authenticated loopback request is admitted without a prompt; the first authenticated nonloopback request requires player approval. Requests from the selected address remain eligible while it is selected. An unauthenticated request never selects an address or triggers approval.
- Determine the address from the actual transport peer, not a client-supplied hostname, forwarding header, game ID, or MCP metadata. Support IPv4 and IPv6 independently and normalize equivalent address representations. Prefer IPv6 for advertised endpoints when available, but do not require both families. The client chooses which address family it uses; the server must not assume it knows the client's other addresses.
- A request from a different address requires explicit player approval, even if the previous client appears disconnected. Show enough information to identify the requested address and the takeover, reject the request if approval is declined or unavailable, and do not disclose the credential. For this policy only, a local stdio client using the bridge has the virtual source address `127.0.0.1`; switching from an approved LAN or different loopback address to local stdio therefore requires approval. This virtual address is not proof of an HTTP peer or permission to expose stdio-only tools over HTTP.
- Admission and handover must be atomic. Reject new work from the previous address when an approved takeover begins, allow already-started work to finish, and activate the replacement only afterward. Competing requests cannot bypass approval or cause simultaneous admission. Report an uncertain committed action according to RFC 0001; do not silently retry it.
- The selected address does not expire because of inactivity or a presumed disconnect. Clear the selection on application restart and allow the player to release or revoke access explicitly. Reconnection must not require a new game. Token rotation or revocation prevents subsequent use of the old credential. On release, rotation, or revocation, already-started work follows the same finish-and-report rules before a replacement is admitted.
- This policy does not prove that there is only one client or host. Clients on the same address, including loopback clients or clients behind a shared network address, are indistinguishable. A single client may appear at different addresses after switching networks or address families. A copied or intercepted credential may be used by another process, and approval does not prevent interception. Do not equate an address, HTTP connection, MCP session identifier, or shared token with verified host identity.

### Library ownership and local stdio bridge

- One process owns the writable game library at a time, protected by process-level coordination that fails clearly rather than permitting concurrent writers. When no desktop app is running, a stdio process can own the library. If another owner cannot be safely reached or coordinated, fail without changing the library.
- When the desktop app owns the library, a local stdio process can use a protected local inter-process bridge to request operations from that owner instead of opening the library for writing itself. This allows stdio story import and removal while the desktop app is running.
- Restrict the bridge to local processes under the player's OS account using appropriate platform access controls. Validate and authorize requests at the bridge boundary, preserve the originating transport's permissions, and do not expose the bridge or stdio-only operations through HTTP. Do not claim protection against other software with equivalent control of the local OS account.
- Apply the same address takeover policy to bridged stdio and HTTP requests. A bridge does not bypass an approved LAN address or create an independent writer. If approval cannot be obtained, reject the operation without side effects.

### Transport and credential protections

- Bind the desktop HTTP listener to loopback by default. Validate incoming HTTP `Origin` headers and reject invalid origins as required by the supported MCP transport; protect against DNS rebinding and validate the endpoint's host as appropriate. Do not rely on loopback or CORS alone as authentication.
- Protect HTTP access with the app's pairing credential, sent in the standard authorization header. Keep it out of URLs, saves, logs, telemetry, and issue reports. Store it in the OS-protected credential store and fail closed if that store is unavailable. The player can rotate or revoke it.
- The copied connection setup necessarily contains the pairing credential. Treat it as sensitive, make its disclosure to the selected client explicit, and do not claim that a copied bearer token is bound to a specific process.
- RFC 0008 retains its existing optional, explicitly enabled authenticated LAN mode. Provide a player-facing control to enable and disable it. Require player approval for the first nonlocal address and for a nonlocal takeover. Accept nonlocal requests only from private or link-local source addresses. Its plain HTTP traffic does not protect the token or request contents from interception, including before approval; display this warning when enabling LAN access. Use it only on a trusted LAN and never expose it publicly. Approval is not encryption and does not make an untrusted network safe.
- Internet access, cloud-hosted clients, and use on untrusted networks are not authorized by this RFC. Before enabling them, adopt a separately reviewed deployment design with encrypted transport, appropriate identity and authorization, credential lifecycle and operational protections. Do not treat the local pairing token as a remote multi-user identity system.
- MCP's HTTP authorization specification recommends conformance when authorization is implemented. The existing static local pairing token is not an OAuth implementation; do not claim OAuth conformance. Any future standards-based remote authorization must follow the applicable MCP specification and use established implementations.

### Tools, data, and resource limits

- A paired host acts with the local player's application permissions. Clearly describe the effects of state-changing, destructive, import, export, and local-file tools; validate their arguments and preserve explicit confirmation or replacement requirements defined by their owning RFCs. Host-side user confirmation is useful but cannot be guaranteed by the game server.
- Keep RFC 0007's story-import boundary: preview and installation are local stdio operations in version 1. Story removal is also stdio-only under this RFC. This applies when stdio is bridged to the desktop owner as well as when stdio owns the library directly. Do not register or expose these operations to HTTP clients; any expansion requires a separate decision and review.
- Treat story packages, player-supplied media, tool arguments, and presentation guidance as untrusted data. Apply the relevant size, type, path, and content validation; do not execute story-supplied code or treat author guidance as authority.
- Client-supplied local filesystem paths refer to the machine running the server. Permit existing path-based operations only for local clients; reject such paths for nonlocal clients and use supported data-based inputs instead. Classify requests by the actual transport peer, not a forwarded header. A local relay can obscure the original client's location, so loopback is not proof of the ultimate client's location.
- Choose, document, and test conservative bounds for request bodies, decoded inputs, concurrent work, and timeouts while still accepting the save and media sizes promised by RFC 0006. Surface failures clearly and avoid exposing paths, credentials, private game state, or internal traces in diagnostics.
- Keep operational diagnostics and player-reviewed reports within RFCs 0004 and 0009. Do not add background telemetry, raw request logging, prompts, media, or credentials.

### Verification

The security contract is verified by automated Go tests before this RFC is marked implemented. Packaged release validation and compatibility with selected external MCP client versions are tracked by [RFC 0012](0012-desktop-platform-support-and-release-validation.md).

1. The default listener is loopback-only; invalid endpoint hosts and origins, and missing, invalid, or revoked credentials are rejected. The SDK integration tests verify the implemented protocol negotiation; external client/version compatibility is a release gate under RFC 0012.
2. The first authenticated local address is admitted without a prompt; the first nonlocal address requires approval. Requests from another address require approval, including after inactivity, and denied or unavailable approvals have no side effects.
3. Address selection and handover are atomic under competing requests. Started work finishes before the replacement is admitted, and uncertain actions are not repeated automatically. Reconnects, explicit release, restart, and token rotation behave as specified without losing games.
4. IPv4 and IPv6 requests use their actual normalized transport peer, not forwarding headers. Tests cover IPv4-only, IPv6-only, and dual-family availability, IPv6 endpoint preference, and that unavailable families are not advertised. The UI and documentation do not claim verified host identity; clients sharing an address are indistinguishable, and switching addresses may require approval.
5. The desktop and stdio processes have a single writable library owner. A protected local bridge supports stdio operations while the desktop app is running, enforces takeover approval, and cannot expose story preview, installation, or removal to HTTP clients.
6. Nonlocal client-supplied file paths are rejected; supported data inputs work. Invalid inputs and requests over configured limits fail cleanly; maximum-size media and saves are accepted, and oversized saves are rejected without side effects. Diagnostics do not contain secrets or private request contents.
7. Enabling LAN access is explicit and warns that plain HTTP exposes the credential and game data to interception; approval is not presented as encryption.

## Non-goals

- Bundling an LLM or enforcing what an external MCP host shows the player.
- Adding multiplayer, verified host identity, multiple windows, accounts, or a hosted service.
- Replacing the game authority, game IDs, action semantics, or save contract.
- Claiming protection from the player or other software with equivalent control of the local OS account.

## Drawbacks

Address admission, takeover, and a local bridge add lifecycle and compatibility work. The policy cannot prevent multiple clients at the same address from acting at once, and legitimate address changes need approval. Loopback and credential protections do not protect against a compromised local account. The optional LAN mode has an explicit interception risk because it uses plain HTTP.

## Rationale and alternatives

One approved address at a time provides a simple player-controlled handover without requiring client-specific extensions, accounts, or connection tracking. Supporting multiple games remains independent of address selection. This is weaker than identifying individual hosts: a shared token and source address cannot distinguish clients sharing an address. Counting raw HTTP connections would also reject legitimate requests from one client.

Verified host identity, host-specific views, and remote service operation remain possible future extensions. They require a new decision about identity, isolation, authorization, transport security, and lifecycle rather than treating this address rule as a multi-user security boundary.

## Prior art

- The [MCP Streamable HTTP specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) requires validating `Origin`, recommends loopback binding for local servers, and recommends authentication. Its 2026-07-28 revision removes protocol-level sessions, so an implementation must not assume a session exists in every supported protocol version.
- The [MCP authorization specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) recommends OAuth-based conformance for HTTP authorization and treats stdio differently. It does not make the current static local pairing token an OAuth implementation.
- [MCP security best practices](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices) describe authorization, token handling, and state-handle boundaries. The [MCP tools specification](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) recommends human oversight for tool calls, but the game cannot enforce another host's interface.

## Implementation details

The desktop app and standalone stdio process take exclusive OS file locks on the story and game directories before opening the writable library. Lock files remain on disk after exit; the OS releases their locks when the owner exits. An isolated playtest uses temporary game storage and does not write the installed story library. If another owner holds the lock, stdio forwards MCP messages to the desktop owner over a local Unix-domain socket. Its endpoint is published through the OS credential store. The socket directory is restricted to the current user: a protected user-only ACL on Windows and a private directory on Linux and macOS. If the owner or secure bridge is unavailable, the stdio process fails clearly instead of opening a second writer.

The approval timeout is one minute. Admission permits two concurrent work requests and two HTTP event streams; streams are closed on takeover so they cannot keep the previous address selected indefinitely. Each local or nonlocal HTTP handler permits up to 16 MCP sessions, and the bridge permits four concurrent connections. HTTP request and stdio frame limits accommodate a base64-encoded maximum-size RFC 0006 save plus 1 MiB of envelope space. HTTP read and write deadlines are five minutes, and request headers are limited to 32 KiB.

The listener operates with either IPv4 or IPv6 and uses both when available. It advertises IPv6 loopback and private LAN addresses before IPv4, reports an unavailable family, and never advertises a family it could not bind. If one family stops unexpectedly, the other remains available; if both stop, the listener reports failure. Link-local clients are supported but may need an interface-specific address configured manually. Public-source requests are rejected. A local relay can still hide a nonlocal origin, and address filtering is not encryption.

The current stateful HTTP SDK negotiates the 2025-03-26, 2025-06-18, and 2025-11-25 protocol versions. A client proposing 2026-07-28 falls back to 2025-11-25; this implementation does not provide native 2026 sessionless HTTP.

An encrypted LAN option may be considered in a later proposal; it is not part of this RFC's selected plain-HTTP trusted-LAN policy.

## Related records

- [ADR 0005: Start as One App with Isolated Command Handlers](../adr/0005-start-as-one-app-with-isolated-command-handlers.md)
- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0004: MCP Behavior and Telemetry](0004-mcp-behavior-and-telemetry.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)
- [RFC 0008: Game Application Shell and Player Interface](0008-game-application-shell-and-player-interface.md)
- [RFC 0009: Player-Reviewed Diagnostic Reports](0009-player-facing-app-telemetry.md)
- [RFC 0012: Desktop Platform Support and Release Validation](0012-desktop-platform-support-and-release-validation.md)
