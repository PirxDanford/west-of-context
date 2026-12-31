# RFC 0009: Player-Reviewed Diagnostic Reports

Status: Implemented
Author: Project contributors  
Date: 2026-09-30

Implementation evidence: the on-demand allow-listed snapshot is built by [diagnostic_report.go](../../internal/gameui/diagnostic_report.go), using coarse connection-error categories from [controller.go](../../internal/gameui/controller.go). The review, confirmation, copy, and browser-launch flow is in [frontend/index.html](../../internal/gameui/frontend/index.html) and [frontend/app.js](../../internal/gameui/frontend/app.js); the public GitHub bug-report form is [.github/ISSUE_TEMPLATE/bug-report.yml](../../.github/ISSUE_TEMPLATE/bug-report.yml). [wails_window_test.go](../../internal/gameui/wails_window_test.go) checks the report allow-list, on-demand collection, and that only the currently reviewed report can be shared. Go tests pass.

## Summary

Provide an on-demand diagnostic report in the player-facing app. The player reviews and may copy the report, confirms before opening the project's GitHub bug-report form, and independently submits the issue. The app does not collect usage telemetry in the background or submit issues automatically.

This replaces the earlier proposal for opt-in ongoing app telemetry. It does not change MCP diagnostics or authorize data collection by external MCP hosts.

## Motivation

Players and maintainers need a way to share useful, reproducible diagnostic information without recording gameplay or operating a separate collection service. A report assembled on demand is visible to the player before sharing and does not require the app to retain a history of usage.

GitHub issues are the reporting channel. The repository is public; issues and their contents are visible to everyone and associated with the submitting GitHub account.

## Guide-level explanation

The player chooses **Report issue** in the top-right of the game window. The app gathers the approved information at that moment and displays the exact report for review. Copying requires no additional confirmation; opening the GitHub issue form does. The player pastes and may edit the report, then independently submits the issue; the app never submits it on their behalf.

Issues and their contents are public and associated with the submitting GitHub account. The report preview explains clipboard retention, and the app warns the player before opening GitHub. Submitting an issue requires an account with permission to create one; players can cancel without affecting play.

## Reference-level explanation

### Collection and report contents

- Gather data only when the player explicitly requests a report. Do not retain activity counters, event histories, timing samples, or queues in anticipation of a future report.
- Include report schema version `1`, the shared product version, operating-system family, MCP listener state (`running`, `stopped`, or `unavailable`), and a broad connection issue category when available. The only issue categories are `credential store unavailable`, `listener could not start`, and `listener stopped`; a running listener reports `none`, and unrecognized or missing states report `unavailable`.
- Do not infer past usage, reliability, performance, or request and response sizes from a single on-demand snapshot. Unavailable information must be omitted or marked unavailable, not fabricated.
- Do not add fields without a separate privacy and purpose review.
- Do not read game saves, action history, request or response payloads, process logs, or external client data to populate the report.
- Report generation must not change game behavior, state revisions, game history, portable saves, or replay exports.

The report must not include player prompts, conversations, model output, story text, dialogue, game or story identifiers, save contents, action history, images, audio, video, credentials, bearer tokens, local paths, filenames, account identifiers, or device fingerprints. The app must not attach files or media automatically.

### Review and GitHub submission

1. The player selects **Report issue** and reviews the complete report in the app.
2. The player may select **Copy report** without an additional confirmation. The app copies only the exact report currently displayed.
3. The player may confirm **Open GitHub issue**. The app opens the repository's bug-report form, which asks what happened, expected behavior, reproduction steps, and the optional report.
4. The player pastes and may edit the report, then independently decides whether to submit it in GitHub. The app does not use a GitHub token, create an issue via the API, or send report contents in a URL.

The issue form does not replace the in-app preview or the player's final review. Clipboard contents may remain available to other applications or clipboard history according to the operating system; the app explains this before copying.

### Storage, deletion, and failure behavior

The generated report exists in memory only for the current review. Cancelling or closing the report discards the app's copy. Copying is allowed only for the exact report currently under review. The app does not persist reports, add them to saves, queue them for later, or transmit them.

Once copied or submitted, data is outside the app's control. GitHub's visibility and deletion behavior, browser history, and clipboard handling are governed by those services and the operating system; the app must not promise it can erase copies.

An unavailable approved field is marked `unavailable`. A failure to generate a report, copy it, or open the issue form is communicated to the player and does not interrupt gameplay. No operation retries or submits in the background.

## Non-goals

- Background collection or automatic transmission of usage, reliability, performance, or MCP request telemetry.
- Measuring past activity that was not recorded, or using the report to establish protocol payload-size or latency distributions.
- Collecting gameplay content, external conversations, files, or generated media.
- Providing a hosted collector, email integration, GitHub authentication, or an app-managed issue-submission API.
- Replacing authoritative action history, process diagnostics, or a player-written bug description.

## Drawbacks

On-demand snapshots cannot show historical usage or intermittent problems unless the player describes them. Public GitHub issues expose submitted content and the user's GitHub identity, and require an appropriate account. Copying also relies on the system clipboard. Maintainers may need to ask follow-up questions.

## Rationale and alternatives

Player-reviewed GitHub issues provide a familiar reporting workflow without operating a telemetry service. Email could offer a less public channel but requires an email client and reveals the sender's address to the recipient. An automatic collector or ongoing opt-in event store could answer more usage questions, but introduces collection, storage, consent, and retention obligations that this proposal avoids.

Any future ongoing telemetry or alternative submission channel requires a separate proposal and privacy review; this report does not authorize either.

## Unresolved questions

None. Any new report fields or reporting channels require a separate privacy and purpose review.

## Related records

- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0004: MCP Behavior and Telemetry](0004-mcp-behavior-and-telemetry.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)
- [RFC 0008: Game Application Shell and Player Interface](0008-game-application-shell-and-player-interface.md)
- [RFC 0010: Session Replay Video Export](0010-session-replay-video-export.md)
