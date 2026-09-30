# Use Semantic Versioning for Compatibility

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

The game application, MCP tool/resource contract, storyline packages, and portable saves evolve independently. Players need to know whether a save or content package is compatible with their installed game, and the project needs a predictable way to distinguish compatible updates from breaking changes. This is the first release baseline; no pre-release save or package formats have shipped.

## Decision Drivers

* Make compatibility expectations visible in releases and exported data.
* Distinguish breaking changes from compatible additions and fixes.
* Allow the engine and content formats to evolve independently.
* Keep every valid save from an earlier released game version importable by shipping safe, tested converters with the game app.
* Avoid silently dropping or changing player state when importing old saves.

## Considered Options

* Use Semantic Versioning for the game application and independently versioned public contracts and formats, with save conversion where needed.
* Use one unstructured version number for the entire game and all content.
* Avoid compatibility versions and accept or reject saves based only on the installed application.

## Decision Outcome

Chosen option: use Semantic Versioning (`MAJOR.MINOR.PATCH`) for the MCP server software, game behavior/contract, canonical storyline package format, and save-game format. The MCP server version identifies the server implementation and is reported through standard MCP server information. The independent game version identifies the game rules and externally visible game behavior. Storyline and save formats have their own versions. The negotiated MCP protocol version is supplied by MCP and is not a project SemVer. A version in one namespace must not be assumed to identify another. A major version signals incompatible changes, a minor version adds backward-compatible functionality, and a patch version contains backward-compatible fixes. Each versioned contract must document its compatibility guarantees.

Portable saves must identify the game version, save format version, and embedded storyline format/version needed to assess compatibility. The MCP server version may be included as export provenance, but it does not by itself determine save compatibility. Each independently versioned surface starts at 1.0.0 for this first release. Future releases must ship and automatically run tested converters as needed so every valid save from an earlier released version remains importable. Conversion preserves the source file and all game meaning. A major format version is used only when a breaking change cannot be avoided through compatible evolution; a major bump does not end converter support for prior valid saves. Corrupt or tampered saves may be rejected, and older apps need not import saves from future releases.

Exact version fields, compatibility checks, and converter behavior are specified in [RFC 0006](../rfc/0006-save-load-and-replay.md), with engine contract versioning in [RFC 0001](../rfc/0001-mcp-game-engine-core.md) and storyline package versioning in [RFC 0007](../rfc/0007-storyline-content-packs-and-discovery.md).

### Confirmation

The MCP server and game report distinct SemVer values; portable saves identify the game and data-format versions needed for compatibility checks. The initial release uses 1.0.0 independently for the server, game, and current data formats. Future compatibility tests cover every format that has actually shipped; conversion never modifies the source save or silently loses state.

## Consequences

* Good, because players and clients can distinguish compatible updates from breaking changes.
* Good, because save and storyline compatibility can be assessed independently of the current application version.
* Good, because app-shipped conversion paths preserve older saves without requiring the current engine to read every historical format directly.
* Bad, because independent version numbers and compatibility guarantees require maintenance and documentation.
* Bad, because maintaining converters for every released save format creates a lasting compatibility obligation.

## Pros and Cons of the Options

### Semantic Versioning for independent contracts and formats

* Good, because the version communicates the expected compatibility level.
* Good, because the engine, MCP contract, storyline format, and save format can evolve independently.
* Bad, because contributors must apply compatibility rules consistently and maintain converters for every released save format.

### One shared unstructured version

* Good, because there is only one version value to record.
* Bad, because unrelated engine, content, and save changes become coupled.
* Bad, because the number alone does not state whether an old save or package remains compatible.

### No explicit compatibility versions

* Good, because there is no version policy to maintain.
* Bad, because import compatibility becomes guesswork and may fail after upgrades.
* Bad, because safe conversion and clear compatibility errors are difficult to implement.

## More Information

* [RFC 0001: MCP Game Engine Core](../rfc/0001-mcp-game-engine-core.md)
* [RFC 0006: Save, Load, and Replay](../rfc/0006-save-load-and-replay.md)
* [RFC 0007: Storyline Content Packs and Discovery](../rfc/0007-storyline-content-packs-and-discovery.md)