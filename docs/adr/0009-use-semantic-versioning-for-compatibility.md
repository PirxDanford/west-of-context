# Use One Product Version and Preserve Save Compatibility

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

The desktop game, MCP server, story-authoring app, and replay encoder ship together. Players and maintainers need one clear product version without maintaining separate release versions for components. Saves and story packages also need enough information to check their data compatibility.

## Decision Drivers

* Maintain a single source of truth for the product version.
* Make release-candidate and stable releases easy to identify.
* Validate story packages and preserve valid saves from stable releases.
* Avoid silently dropping or changing player state during save conversion.

## Considered Options

* Use one semantic product version, retaining data-format identifiers where needed for compatibility.
* Maintain independent release versions for each component and data format.
* Use no explicit product or compatibility versions.

## Decision Outcome

Use one Semantic Versioning product version for the game, MCP server, story-authoring app, and replay encoder. The source of truth is [`internal/game/VERSION`](../../internal/game/VERSION); the first release candidate is `1.0.0-rc.1`. The MCP server reports this same product version through MCP server information, and game results use it as `game_version`. Component release versions and a separate build number are not maintained. The MCP protocol version is negotiated separately and is not the product version.

Save and story-package format identifiers describe data compatibility; they are not component release versions. A story may also have its own author-managed content version. Portable saves retain the product version and the existing save and embedded-story format identifiers. Story packages retain their format identifiers and minimum compatible product version. These fields enable validation and conversion; changing the product version does not by itself change a data format.

Each stable release must import every valid save produced by an earlier stable release. It must ship and automatically run tested converters when needed. Conversion is atomic, preserves the source file, and preserves all game meaning. A data-format change does not end this obligation. Corrupt or tampered saves may be rejected, and older releases need not import future saves.

Release-candidate saves are outside the stable-release compatibility guarantee. The project will make a best effort to provide and use converters for them, but they may not be importable by later release candidates or stable releases. Development-build saves have no compatibility guarantee.

Exact save and package compatibility behavior is specified in [RFC 0006](../rfc/0006-save-load-and-replay.md) and [RFC 0007](../rfc/0007-storyline-content-packs-and-discovery.md).

### Confirmation

The game and MCP server report the same product version; the desktop executables and replay encoder can print it. Compatibility checks accept valid prerelease versions in SemVer order. Future compatibility tests cover valid saves from stable releases; conversion never modifies the source save or silently loses state.

## Consequences

* Good, because all bundled components share one release identity.
* Good, because data compatibility can still be assessed without separate component releases.
* Bad, because stable-release save converters require ongoing maintenance.
* Bad, because data-format identifiers and product versions must not be confused.

## More Information

* [RFC 0001: MCP Game Engine Core](../rfc/0001-mcp-game-engine-core.md)
* [RFC 0006: Save, Load, and Replay](../rfc/0006-save-load-and-replay.md)
* [RFC 0007: Storyline Content Packs and Discovery](../rfc/0007-storyline-content-packs-and-discovery.md)
