# RFC 0009: Player-Facing App Telemetry

Status: Draft  
Author: Project contributors  
Date: 2026-09-30

## Summary

Propose optional telemetry collection by the player-facing desktop app to understand product usage and reliability, and to gather evidence before deciding whether MCP scene/context payloads need optimization. Telemetry is separate from authoritative game history, MCP process diagnostics, portable saves, and voluntary player reports. This RFC does not itself decide that protocol optimization is needed or prescribe a change.

## Motivation

The app currently has no product telemetry. Without it, maintainers have little evidence about which app workflows are used, where players encounter errors, or whether a release affects reliability. Telemetry could help prioritize improvements, but game sessions may contain personal, creative, or sensitive content. Collection must therefore be explicit, minimal, and reviewable.

RFC 0004 defines MCP process diagnostics and explicitly keeps general request telemetry disabled. This RFC proposes a separate policy for the player-facing app; it does not change the MCP protocol contract or authorize automatic collection by external MCP hosts.

## Guide-level explanation

Telemetry is a small, structured report about app behavior, not a recording of play. It may describe an event such as opening the library, starting a game, switching views, exporting a save, or encountering a broad error category. It must not contain what the player typed, what a narrator/model answered, story prose, save contents, or generated media.

The initial recommendation is that telemetry is off until the player explicitly opts in. The app should explain the categories collected and provide a persistent way to turn collection off. Turning it off stops future collection and removes any locally queued, unsent telemetry.

Telemetry must never change game behavior, create or resolve game actions, advance a state revision, or become part of game history or a portable save. The player can still play normally with telemetry disabled or without a network connection.

## Reference-level explanation

### Scope

- Define the telemetry categories, event schema, and privacy boundary for the native player-facing app.
- Define consent, settings, collection start/stop, offline handling, export/transmission, retention, and deletion behavior.
- Permit instrumentation of app-owned UI workflows and coarse outcomes from the app's own MCP/game integration, without recording request or response content.
- Keep server diagnostics, action history, save contents, crash dumps, and voluntary player feedback under their existing or separate contracts.

### Candidate event categories

The following allow-listed event categories are candidates for an initial release:

- **Usage:** app launch/exit, library or play view opened, game started/resumed, and save import/export completed.
- **Reliability:** operation category, applied/rejected/failed result class, and a stable broad error category.
- **Performance:** coarse duration buckets for selected app operations, such as launch, game start, save/load, or view refresh.
- **Presentation:** modality requested and success/failure category, without image, audio, SVG, or generated content.
- **Protocol efficiency (candidate):** coarse size buckets and timing for scene/context responses and media request handling, without storing payloads or content. This may help establish whether clients or the app encounter a measurable size or latency problem.

Each event must have a schema version and a documented purpose. The app must use an allow-list; arbitrary event names or fields must not be emitted. Exact event selection is unresolved and should be justified by a product question that the measurement can answer. Protocol optimization is a future decision: measurements may show there is no problem, in which case no optimization proposal is needed.

### Prohibited data

Telemetry must not include:

- Player prompts, typed text, chat history, narrator instructions, model answers, or tool argument/result bodies.
- Story text, dialogue, journal content, custom story identifiers, save data, or action-history entries.
- Images, audio, SVG, generated presentation, filenames, filesystem paths, or other local content.
- Replay-video exports or their contents; a player-initiated export is not a telemetry event or attachment.
- Account identifiers, device fingerprints, IP-derived identifiers, or stable game IDs.

The app may include its own version, operating-system family, protocol version, a coarse feature category, and a random session-scoped identifier when needed to group events from one app run. A persistent installation identifier is not proposed for the initial version; any exception requires a separate privacy justification and user control.

### Consent and settings

Telemetry is opt-in. The app must not send telemetry before the player has enabled it. The settings view should show a plain-language explanation of the categories, collection purpose, recipient, and retention policy before consent is requested.

The player must be able to disable telemetry at any time without affecting game functionality. The opt-in state must be visible in app settings and survive restarts. If the app supports separate usage, reliability, or performance controls, each category must be independently described; otherwise, one clearly scoped toggle is preferable to ambiguous bundled consent.

### Storage and transmission

No telemetry is written to portable game saves, replay-video exports, or mixed into the authoritative gameplay-action store. The app may buffer a bounded number of events locally while the player has opted in and the network is unavailable. Disabling telemetry must discard unsent events. See [RFC 0010](0010-session-replay-video-export.md) for the separate player-initiated video-export proposal.

The project has not selected a collection endpoint, deployment operator, or retention period. Before enabling transmission, the project must document the endpoint and data recipient, transport security, event retention/deletion schedule, and how players can request deletion when events are linked to an identifier. Third-party analytics SDKs are not part of this proposal.

### Voluntary feedback

A player-authored feedback report is not telemetry. If the app later provides a feedback action, the player must review and explicitly submit its contents. It must not attach a save, transcript, prompt, model output, or media automatically. Feedback submission must remain separate from the telemetry toggle and must not be required for play.

### Failure behavior

Telemetry collection, buffering, or transmission failures must not block startup, gameplay, save/load, or MCP requests. The app must not retry indefinitely or let telemetry failures alter game results. Telemetry-specific diagnostic logs must not include prohibited data.

## Non-goals

- Collecting prompts, model responses, or conversation transcripts.
- Saving telemetry in portable game saves or using it as a replacement for action history.
- Measuring, ranking, or certifying models or MCP clients.
- Automatically submitting player feedback or uploading gameplay content.
- Selecting an analytics vendor or defining hosted account infrastructure in this RFC.

## Drawbacks

Opt-in telemetry yields less data than default-on collection and may underrepresent players who encounter difficulties. Event schemas and consent settings create maintenance work. Even coarse events can reveal behavioral patterns, and durable offline queues add local data-handling obligations.

## Rationale and alternatives

[Visual Studio Code's telemetry controls](https://code.visualstudio.com/docs/configure/telemetry) distinguish usage, error, and crash reporting and let users turn telemetry off. This is useful precedent for explicit categories and a persistent control, not a policy to copy directly. [OpenTelemetry metrics](https://opentelemetry.io/docs/concepts/signals/metrics/) describe aggregated measurements, while [traces](https://opentelemetry.io/docs/concepts/signals/traces/) describe individual operation lifecycles. These are optional implementation vocabularies; they do not decide consent, purpose, or retention.

Alternatives include collecting nothing, enabling opt-in aggregate telemetry, collecting identifiable usage analytics, or storing full request/response traces. This proposal favors opt-in, content-free app events. Identifiable analytics and full payload capture are rejected because they exceed what is needed to learn which app workflows work and would create unnecessary privacy risk.

## Unresolved questions

- Which candidate event categories answer concrete product questions well enough to justify collection?
- Should consent be one opt-in for all approved categories, or separate opt-ins for usage and reliability/performance data?
- Should offline telemetry be buffered at all, and if so, what size and expiration limit should apply?
- What service, if any, will receive telemetry, who operates it, and what retention/deletion period is supportable?
- Is a persistent pseudonymous installation identifier necessary, or are session-scoped events sufficient?

## Future possibilities

If telemetry is approved, a later implementation proposal should provide an event registry, data-flow and retention details, UI consent copy, deletion behavior, and tests proving disabled telemetry sends and stores nothing. Hosted or multiplayer operation requires a separate threat-model and data-governance review.

## Related records

- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0004: MCP Behavior and Telemetry](0004-mcp-behavior-and-telemetry.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0008: Game Application Shell and Player Interface](0008-game-application-shell-and-player-interface.md)
- [RFC 0010: Session Replay Video Export](0010-session-replay-video-export.md)
