# Changelog

Notable player- and developer-facing changes are recorded here. Product and data-format identifiers follow ADR 0009.

## [Unreleased] - 2026-09-30

First release baseline. The game, MCP server, story author, and replay encoder share the product version `1.0.0-rc.1`. Data-format identifiers remain available for compatibility checks. This release does not guarantee compatibility with unpublished development saves or packages.

License the project under Apache 2.0, retain CC0 for the built-in stories, and clarify commercial use of user-created stories and exports.

Add a player-reviewed diagnostic report and public GitHub bug-report workflow. The app collects no background telemetry and never submits issues automatically.

Allow selecting and reviewing a saved game snapshot for local replay video export using the shared play view, including saved audio review, manual pacing, progress, and cancellation.

Preserve complete story packages in saves, retain ordered replay media, and allow supported save and media sizes over local MCP HTTP.

Add address-based MCP approval, opt-in trusted-LAN controls, exclusive library ownership, and a protected local stdio bridge. Story import and removal are available only through stdio.