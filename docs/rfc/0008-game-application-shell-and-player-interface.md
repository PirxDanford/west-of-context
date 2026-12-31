# RFC 0008: Game Application Shell and Player Interface

Status: Implemented  
Author: Project contributors  
Date: 2026-09-29

Implementation evidence: the desktop entry point starts the authenticated HTTP MCP service and Wails window in one process in [main.go](../../cmd/west-of-context/main.go); MCP tools update the shared UI controller in [server.go](../../internal/mcpserver/server.go); the Wails projection reads current engine context and action history in [wails_window.go](../../internal/gameui/wails_window.go) and [engine.go](../../internal/game/engine.go). Focused tests cover dashboard/session projection, selected-game actions, rejected-command feedback, image revision matching, bearer authentication, LAN opt-in, and pairing-token rotation. Windows native build and the full Go test suite pass. Packaged platform support and screen-reader validation remain release gates under [RFC 0012](0012-desktop-platform-support-and-release-validation.md); this status does not claim those gates have passed.

## Summary

Define the local, Steam-launchable native game application: its MCP connection dashboard, optional game/session views, window lifecycle, and relationship to external MCP clients, narrators, and renderers. The game engine remains the authority for game state and outcomes.

## Motivation

The application must be usable as a standalone desktop product, including when launched through Steam, while remaining connectable to external MCP clients. It therefore needs a network MCP listener and a native first page that explains whether the listener is ready and how a client can connect. The interface must not introduce implicit game selection or a second source of game state.

## Guide-level explanation

The game application is a native desktop executable. It owns the game library, the engine, and the lifecycle of its native window and local MCP integration. The window and MCP tools operate on the same validated application commands and shared engine; the UI does not mutate state directly. The engine remains authoritative, and each game operation targets the stable `game_id` defined in [RFC 0001](0001-mcp-game-engine-core.md).

Every launch opens the same MCP connection dashboard, not the last selected game view. The dashboard prioritizes app/service status and connection details over story content. One native window is supported; multiple tabs and separate windows are out of scope. The app has no text command-entry box: players use an external MCP client for narration and gameplay commands. Closing the native window closes the app and its MCP listener; persisted games remain available on the next launch under [RFC 0006](0006-save-load-and-replay.md).

The app provides its own player-facing UI while continuing to support external MCP clients. It does not require a bundled LLM or media renderer. Narration responsibilities remain with [RFC 0003](0003-narration-layer-and-llm-agnostic-player-interface.md), and generated media remains optional under [RFC 0005](0005-scene-descriptor-schema-and-rendering-pipeline.md).

## Reference-level explanation

### Scope

- Define the application shell's responsibilities and boundaries with the engine and MCP adapter.
- Specify primary views for the local game library, an active game, and application preferences or diagnostics.
- Define how starting, resuming, switching, opening, focusing, closing, and removing games map to UI actions.
- Define window ownership, multiplicity, focus, restoration, and close/quit behavior.
- Ensure every UI operation targets an explicit `game_id`; view selection must not change engine command semantics.
- Define how the UI presents current scene, inventory, character status, journal, action results, rejected commands, and recoverable errors using engine-provided data.
- Define how a desktop app launches, monitors, and shuts down its local MCP server or other application services.
- Preserve access for external MCP clients and avoid requiring a particular LLM, narrator, or renderer.
- Require screen-reader support and adjustable text/UI scaling; define platform-specific accessibility expectations for launch.

### Proposed interaction contract

The first demonstrator uses one Wails v2 window. Its semantic HTML, CSS, and JavaScript assets are embedded in the Go executable and rendered by the operating system's WebView; the app does not launch a separate browser, expose a web UI over its network listener, or fetch remote assets. Windows uses WebView2; Linux builds require the platform GTK/WebKit dependencies. The existing Ebitengine audio decoder/player remains limited to MCP-supplied audio playback and does not own or draw the application window. Steam packaging, WebView prerequisites, and the final supported platform matrix are release work under RFC 0012.

- Normal launch opens the MCP connection dashboard and starts the Streamable HTTP MCP listener in the same process. The dashboard shows listener status, address and port, and offers a copy action for MCP connection setup only: endpoint, transport, and bearer `Authorization` header. It never copies game, story, or session data. The listener binds to loopback by default; the player may explicitly enable authenticated LAN access after confirming the LAN is trusted. LAN traffic uses plain HTTP, so the bearer token is not protected from network interception; never expose this port publicly. Cloud-hosted MCP clients are not supported in the first release. The compatibility targets are VS Code with GitHub Copilot, Claude Code, and Cursor, whose documented HTTP MCP configurations support request headers. `-mcp-only` remains available as a headless stdio mode for development and automation.
- The app generates a high-entropy bearer pairing token for MCP HTTP access. The token is sent only in the standard `Authorization: Bearer` header, never in a URL, save, log, or telemetry. The player can rotate/revoke it from the connection dashboard. Store it in the OS-protected credential store: Windows Credential Manager, Linux Secret Service, or macOS Keychain. The selected keyring dependency provides these platform backends; packaged availability and failure behavior remain release gates under RFC 0012. Copied setup values contain no credentials other than this MCP token.
- This first-release pairing token identifies permission to connect to this local app; it is not a player account, game identity, or authorization model for a public service. Keep transport authentication behind a replaceable boundary so a future separately deployed game server can use an appropriate identity and authorization provider without changing game commands or putting credentials in game saves.
- Normal play actions and game selection are initiated through MCP tools. The native window can display the discovered map. An isolated authoring playtest additionally allows movement, puzzle answers, and enabled hints directly in the window; see RFC 0014. Local replay export controls may select a saved game for review without changing the selected game or invoking game actions; see RFC 0010. Closing the operating-system window stops the app, its listener, and its other application services; it does not delete persisted games.
- Starting a run creates the game through the application command boundary and opens its play view only after `start_game` returns a `game_id`. A failure leaves the dashboard visible and reports only the relevant error and a useful next step.
- Selecting a run uses its `game_id` and reads fresh engine context before presenting it. The window refreshes from engine context and state revisions rather than treating its view model as authoritative. Persisted games can be loaded after restart under RFC 0006, but every launch returns to the same connection dashboard.
- The app UI emphasizes MCP connection status and session metadata, such as selected game identity/version, action count, and latest operation status. It uses state revision internally to match media to current engine state but does not display the revision. Detailed story content is secondary; the UI never treats player prose or generated narration as authoritative state.
- MCP calls carry an explicit `game_id`. `show_game_view` selects the requested game's view; `show_game_library` returns to the connection dashboard. `start_game` and game action calls select the affected game in the window. `get_game_ui_state` reports the current view and game selection.
- Game deletion is not part of the first UI prototype.

Outside isolated authoring playtests, the UI is a read-only projection of app and engine state and does not call mutating engine operations. The first page is a connection/status dashboard rather than a detailed game view. A secondary game view may show limited context and status. Client-created PNG or JPEG images can be sent through `display_game_image`; client-authored SVG markup can be rendered through `display_game_svg`. Media appears only for the matching game and state revision. The game executable validates raster uploads and rasterizes SVG for display, without generating or authoring artwork. The transfer contract is specified by [RFC 0005](0005-scene-descriptor-schema-and-rendering-pipeline.md).

All displayed text must be available to platform screen readers and text/UI scaling must be adjustable. Gameplay and view selection remain MCP-only; keyboard input is not required for game commands. Assistive technologies may use keyboard input to navigate or read the app UI. The Wails frontend uses semantic HTML controls, labels, focus indicators, live regions, and adjustable text sizing in the operating system's WebView. Windows Narrator/NVDA, Linux Orca, and macOS VoiceOver are validation targets for the platforms selected by RFC 0012. Semantic markup and WebView integration are an implementation approach, not proof of support; do not claim accessibility complete until packaged-build checks pass.

Player-facing errors contain only information relevant to the failed operation and a recovery step when one is known. The app does not expose a diagnostics page or raw technical traces; process diagnostics remain separate under [RFC 0004](0004-mcp-behavior-and-telemetry.md).

The play view hides `state_revision` and displays an `ACTION TRACKER` count. It starts at 0 for a new game and reflects the number of recorded actions for the selected game. This display count does not change the 1-based action numbers in the engine's action history.

### Boundaries

The app shell may coordinate presentation and process lifecycle, but it must not:

- Keep a competing copy of authoritative game state or silently replay a command after an uncertain response.
- Infer a target game from the most recently focused window when constructing an engine or MCP request.
- Let narration or renderer output directly modify game state.
- Treat closing a window as deleting, exporting, or saving a game unless the user explicitly chose that operation and RFC 0006 defines its semantics.
- Expose an unauthenticated MCP listener to the LAN or public internet. Remote/cloud access requires a separate authenticated relay or hosted-server design and threat model.
- Treat bearer authentication on the first-release LAN listener as encrypted transport or enable it on an untrusted network.

The shell should use the same application command handlers as the MCP adapter where practical, consistent with [ADR 0005](../adr/0005-start-as-one-app-with-isolated-command-handlers.md). UI-specific presentation state, such as the selected view or window geometry, is not game state and must not advance a game's `state_revision`.

### Non-goals

- Redefining engine state, actions, game IDs, or MCP result/resource contracts; see RFC 0001.
- Selecting final Steam packaging, production desktop polish, or release platform policy.
- Bundling or selecting an LLM, writing narrator prompts, or defining model-provider integrations; see RFCs 0003 and 0004.
- Defining scene descriptor or renderer behavior; see RFC 0005.
- Defining save formats, autosave, crash recovery, or portable game storage; see RFC 0006.
- Defining storyline package formats, discovery, or import UI; see RFC 0007.
- Defining hosted, multiplayer, or cross-device synchronization behavior.

## Drawbacks

A graphical application adds packaging, platform, accessibility, listener lifecycle, and connection-security work to a project that can already be used through an MCP host. The UI must keep connection status and session metadata synchronized with the same authoritative engine used by connected clients.

## Rationale and alternatives

A distinct shell contract makes the game usable without assuming that every player wants to configure an MCP client, while preserving the engine's model-agnostic MCP interface. Treating the shell as a view over the same application handlers avoids a second gameplay implementation.

Alternatives include remaining stdio-only and relying entirely on third-party MCP clients, embedding a specific LLM client into the game, or allowing the UI to own game state. Stdio remains available as a headless mode, while the standalone desktop app exposes a loopback listener and an explicit authenticated LAN mode. A LAN listener does not make the app reachable from cloud-hosted MCP clients; those require a separately designed relay or hosted endpoint. Bundling a narrator couples the product to a model/client choice. UI-owned state weakens consistency with MCP clients and is therefore rejected.

## Prior art

[MCP's architecture overview](https://modelcontextprotocol.io/docs/learn/architecture) defines the MCP host as the AI application that owns MCP clients and routes model tool calls to servers. Models generally do not connect directly to the game server. A same-computer host can connect to loopback; a host on another LAN device needs LAN access; a cloud-hosted host cannot reach a private LAN without a relay or public endpoint. The [Streamable HTTP transport](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) warns servers to validate `Origin`, bind local services to localhost by default, and implement authentication. The [authorization specification](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization) recommends OAuth conformance for HTTP authorization. These requirements inform the loopback default and authenticated LAN mode; public cloud access remains a separate design.

[Wails v2](https://wails.io/) hosts a Go application window with a frontend rendered by the platform WebView and supports embedding static assets in the executable. This fits the local-only shell without a separately served web application. WebView accessibility depends on the target OS runtime and must be tested with the named assistive technologies; semantic HTML alone is not a compatibility guarantee. The dashboard, network listener, and shared-process lifecycle remain product-specific decisions. Reviewed 2026-09-30.

## Unresolved questions

No application-shell contract questions remain. Platform support, packaged accessibility, and minimum MCP client versions are release decisions tracked in [RFC 0012](0012-desktop-platform-support-and-release-validation.md); RFC 0008 does not claim those validations are complete.

Stronger remote authentication and deployment remain future work in [RFC 0011](0011-mcp-authentication-and-remote-deployment-security.md).

## Future possibilities

The shell could support multiple narrator providers, direct non-LLM play, optional media panels, accessibility-focused layouts, and additional operating systems without changing the authoritative engine contract. A future product may split the game server from the desktop app and offer access to other players over general networks. That deployment requires a separate identity, authorization, and operations design; the local pairing token is not sufficient for that service and is covered as a future security decision in RFC 0011.

## Related records

- [ADR 0002: Accept Structured Commands and Keep Game State Authoritative](../adr/0002-structured-command-input-and-authoritative-game-state.md)
- [ADR 0005: Start as One App with Isolated Command Handlers](../adr/0005-start-as-one-app-with-isolated-command-handlers.md)
- [ADR 0007: Use Go for the Initial Game Engine](../adr/0007-use-go-for-the-initial-game-engine.md)
- [ADR 0008: Identify Game Instances with Stable IDs](../adr/0008-identify-game-instances-with-stable-ids.md)
- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0003: Player-System Interpretation and Presentation](0003-narration-layer-and-llm-agnostic-player-interface.md)
- [RFC 0005: Scene Descriptor Schema and Rendering Pipeline](0005-scene-descriptor-schema-and-rendering-pipeline.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)
- [RFC 0011: MCP Authentication and Remote Deployment Security](0011-mcp-authentication-and-remote-deployment-security.md)
- [RFC 0012: Desktop Platform Support and Release Validation](0012-desktop-platform-support-and-release-validation.md)
