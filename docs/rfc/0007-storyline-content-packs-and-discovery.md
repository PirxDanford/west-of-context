# RFC 0007: Storyline Content Packs and Discovery

Status: Implemented  
Author: Project contributors  
Date: 2026-09-29

Implementation evidence: [library.go](../../internal/storylib/library.go) validates JSON source, builds deterministic `.wocstory` archives, installs and discovers packages, enforces asset/archive limits, and reads the independent package and embedded-story schema versions. [main.go](../../cmd/west-of-context/main.go) exposes source-directory installation; [server.go](../../internal/mcpserver/server.go) exposes local MCP preview, install, list, and removal tools. Schema compatibility, SemVer, package determinism, asset validation, archive security, discovery, and Brassbound behavior are covered by [library_test.go](../../internal/storylib/library_test.go) and MCP integration coverage in [server_test.go](../../internal/mcpserver/server_test.go).

## Summary

Define a player-friendly way to author, import, validate, discover, install, and organize storylines as content packages. The engine consumes one versioned, data-only package format; authoring formats are handled by separate importers. Version 1 uses a ZIP container with a JSON runtime document and optional package-local assets. Import is previewable and validation is mandatory before installation.

## Motivation

Players should be able to add a story without modifying the game application. Authors may prefer different editable source formats, while the engine needs one versioned, validated representation it can consume consistently. The first source format should match the current structured Go storyline model and avoid introducing a scripting runtime. Local MCP clients can submit that source for preview and explicit installation, so the import surface must treat every field and asset as untrusted.

## Guide-level explanation

A story author starts with a UTF-8 JSON source document and optional package-local assets. The validator checks its schema and references, then writes a self-contained `.wocstory` package. Local MCP tools can validate a submitted JSON source and its bounded assets without installing them; a separate explicit operation installs the validated package. Players can copy or remove package files in author folders under the local `storylines/` content root without modifying the game application.

Every source, package, and asset is untrusted. Import does not execute content, access paths named by the content, or install implicitly. Remote/network MCP transport is not supported for import in version 1.

## Reference-level explanation

### Scope

- Define the boundary and lifecycle of an independently copyable storyline package.
- Define a versioned canonical package container and data representation.
- Specify how preview, validation, installation, listing, and removal are exposed through local MCP tools.
- Compare package discovery rules, directory layouts, stable identifiers, and display metadata.
- Define the supported prose, world structure, conditions, choices, and state effects in the canonical package.
- Define references between scenes and references to package-local assets.
- Address format versioning, validation errors, missing dependencies, and package compatibility.
- Consider source attribution and provenance fields for player-provided or redistributed stories.
- Define the security boundary and threat model for uploaded files, importers, and installed packages.

### Non-goals

- Choosing or implementing the game's core state model or command API; see RFC 0001.
- Defining the rules for combat, checks, or randomness; see RFC 0002.
- Defining a general-purpose narrative scripting language or running package-supplied code.
- Executing scripts or arbitrary code supplied inside a storyline package; packages are data, not plugins.
- Defining a central catalog or tracking system; package relationships and dependencies should be described within the content records themselves.

### Agreed design direction

The canonical package is a ZIP archive with the `.wocstory` extension. Its required entries are `manifest.json` and `story.json`; optional media files live below `assets/`. The first release package format is 1.0.0. Readers accept compatible same-major package versions only when all required data and supported fields validate; unpublished development versions are not treated as release history. ZIP is a transport/container only. The canonical runtime data is UTF-8 JSON, validated into the engine's typed storyline model before use. No archive entry is executable, and no package may contain scripts, plugins, or dependencies on host paths or networks.

The package and embedded story schema have format identifiers for data compatibility, not separate component release versions. The manifest carries `format_version`, `story_format_version`, a stable `story_id`, `story_version`, title, author/source/attribution metadata, language, minimum compatible product version, and a SHA-256 digest for `story.json` and each asset. The story document carries the engine-supported world records and references assets by package-relative logical path. The JSON source format for version 1 is the same typed data shape as `story.json`; its authoring directory may include an `assets/` folder. Importers for other formats compile to this shape rather than expanding the runtime semantics.

The archive has this logical layout (directories are implicit ZIP entries and are not required):

```text
<story-title>-v<story-version>.wocstory
	manifest.json
	story.json
	assets/<relative-path>
```

`manifest.json` requires `format_version`, `story_format_version`, `story_id`, `story_version`, `title`, `language`, `minimum_game_version`, and `files`. Legacy packages without `story_format_version` are read by inferring the embedded schema version from their `format_version`; new packages always write the field. `author`, `source`, `attribution`, and `license` are optional descriptive metadata; the installer does not claim to verify ownership or licensing. `files` lists `story.json` and every asset exactly once with its normalized relative `path`, declared `media_type`, and lowercase SHA-256 digest of the uncompressed bytes. The importer generates this file list and its hashes; source JSON need not provide them. The digest detects corruption and mismatches, not publisher authenticity. The `story_id` must be a lowercase UUID v4 and match `story.json`; package filenames are descriptive and need only use the `.wocstory` extension. Both the authoring app and installed library use a normalized title and story version (for example, `the-brass-meridian-v1.1.0.wocstory`). `story_format_version`, `story_version`, and `minimum_game_version` are SemVer values.

Optional `manifest.age_assessments` is an array of `{ "system": "...", "level": "..." }` author self-assessments. Each reference system can occur at most once. `custom` uses a string minimum age from `"0"` through `"120"`; the supported reference systems and levels are defined by the shared story library. Unknown systems, levels, and duplicate systems are rejected during both import and package discovery. A missing or empty array means **unrated: treat as mature**. Each unassessed reference system also defaults to mature; the game does not infer a rating for one system from another.

These assessments are unverified author statements, not official classifications, safety guarantees, or age verification. Reference-system names and categories are presented without official logos or certification claims. `list_storylines` and `start_game` return a `content_advisory` with the unrated default or labeled self-assessments; an external player system decides whether to display it. Existing packages without this optional metadata remain unrated without being rewritten.

`story.json` is a UTF-8 JSON object with the current `game.Storyline` fields: `id`, `version`, `title`, `start_location`, `locations`, and optional `inventory`, `character`, `journal`, and `quest_flags`. Version 1 adds optional `asset_paths` to a location; each value is a package-relative path for a presentation-only scene image and must identify a PNG or JPEG listed in `manifest.files`. Location, entity, dialogue, item-use, and character records otherwise use the typed fields defined by the engine. `id` and `version` must equal the corresponding manifest values. Absolute paths, traversal, and external URLs are invalid. Object keys representing IDs must be unique, and all exits, start locations, entity references, item references, and asset references must resolve. A duplicate JSON object key is invalid rather than first-wins or last-wins.

The embedded storyline schema identifier is declared by `manifest.story_format_version`. Schema 1.0.0 includes optional item-use checks, story-authored presentation profiles and stable event IDs for profile transitions, spatial relations, and scene viewpoints. Schema 1.1.0 adds explicit item pickups and once-per-game event item rewards. Schema 1.2.0 adds engine-checked puzzles as specified in [RFC 0014](0014-game-in-game-narratives-and-puzzle-resolution.md). These identifiers describe data compatibility; the bundled software shares one product version. The game accepts supported older 1.x schemas but rejects newer or different-major schemas. For source imports, an omitted `story_format_version` defaults to the package version; canonical packages always write it explicitly.

Version 1 supports the current engine's declarative model: locations, named exits, visible entities, dialogue topics/responses, initial inventory and character data, journal facts, quest flags, and declared item-use effects. Conditions and effects are limited to explicitly typed, engine-defined fields and operations.

Story schema 1.0.0 supports optional `check` and `failure_outcome` fields on an item-use rule. The check uses the typed rule fields in RFC 0002: rule ID, dice, selection, modifiers, target, comparison operator, and disclosure. `check` and `failure_outcome` must appear together. If the check fails, the item-use command is a resolved applied action with the failure outcome and random audit, but does not consume the item or apply its journal/quest effects; the player may retry. On success, the declared item-use outcome and effects apply.

Story schema 1.0.0 supports authored presentation profiles: stable profile IDs and labels, standard bounded `narration_intensity`, `voice_style`, and `visual_style` values, and optional `author_guidance` up to 2 KiB of UTF-8 text. Stories may fix a default profile, allow selection at game start, and map stable location/item-use event IDs to profiles. Profile guidance is untrusted, non-executable, and does not change story events or game state.

Story schema 1.0.0 supports optional per-location `spatial_relations` and `available_perspectives` arrays. Each spatial relation has a `subject_id`, an author-defined, trimmed UTF-8 `relation` label (up to 128 bytes), and an `object_id`; both IDs must refer to distinct visible entities in that location. Each perspective has a stable location-local `id`, player-facing `label`, and optional `description` (up to 2 KiB UTF-8). The scene resource exposes these authored records. A player client may select one of the listed perspectives for presentation, but that selection is not sent as a game action, does not change authoritative state or outcomes, and is not stored in the save. A record with an unknown effect or unsupported rule is rejected; prose is never parsed as instructions. General branching-script languages, arbitrary expressions, and external function calls are not part of version 1.

Story schema 1.1.0 supports explicit pickup sources on visible entities and story events that grant declared items once per game. Event rewards may trigger on entering a location, taking an item, or successfully using an item. Pickup and fired-event state is authoritative and persists in saves; reward events only add items and cannot run code or apply arbitrary state changes.

Stories using these acquisition features require product version `1.0.0-rc.1` or later.

The first importer accepts JSON source only. Its UTF-8 source document is an object with `manifest` and `story` members; `manifest` uses the required identity/metadata fields above, while the importer generates `format_version` when omitted and generates `files` and hashes. `story` uses the `story.json` shape below. CLI import reads a source directory containing `source.json` and `assets/`; local MCP preview accepts the JSON document and a bounded list of assets, each with a normalized relative `path`, `media_type`, and `data_base64`, never arbitrary filesystem paths or an archive. Preview returns validation issues and does not change the installed library. Installation is a separate operation that validates again and atomically writes the canonical archive. Additional importers (for example Twee, Ink, or Yarn) require explicit mappings and must not execute source scripts or commands.

### Package identity and lifecycle

One package represents one version of a selectable storyline and is a single copyable file. `story_id` is a lowercase UUID v4 assigned at authoring time and remains unchanged across title, folder, or story-version changes. A distinct edition intended to be independently installed receives a distinct ID. A package contains no other package, and package-local assets are embedded in its archive.

The package's `story_version` identifies narrative/content changes; `format_version` identifies the package/schema contract. Both use SemVer. Readers accept compatible format versions with the same major version, ignore unknown optional metadata fields, and reject unsupported required fields, unknown effect types, or a different major version. A breaking schema change increments the major version. No implicit conversion or best-effort interpretation is allowed; any future converter must be explicit and tested.

The engine retains the current authority boundary: validate the package and copy the validated typed storyline into a new game instance before returning a game ID. That copy is immutable for the lifetime of the run. Removing or replacing an installed package does not alter existing games.

### Security considerations

MCP import tools are available only on the local stdio server in version 1, under the current OS user's authority. The server must not expose these operations over unauthenticated network transport. A future remote transport requires a separate authentication/authorization and threat-model review.

The import boundary enforces these initial limits: JSON source at most 2 MiB; at most 64 assets; each asset at most 8 MiB; total decoded asset bytes at most 32 MiB; canonical archive at most 34 MiB compressed; and no more than 256 entries in an installed archive. Version 1 allows only PNG and JPEG image assets, with decoded dimensions no greater than 8192 pixels per side or 40 million pixels total. Reject malformed UTF-8, invalid JSON, duplicate JSON keys, duplicate archive paths, absolute paths, `..` traversal, symlinks, encrypted entries, nested archives, unsupported media types, and content that exceeds limits. Archive readers must cap decompressed bytes before allocating or writing. Assets use normalized relative paths under `assets/`; installation writes only a newly generated archive under the content root, never files at source-provided paths. Asset references are presentation-only and do not change gameplay; SVG, audio, and video assets are deferred. The interoperable generation targets for future presentation tooling are documented in [Media Codec Profile](../media-codecs.md); that profile does not expand the v1 package allowlist.

Preview is side-effect-free. Installation revalidates input, writes to a temporary file in the author folder, flushes/closes it, and installs it without overwriting an unrelated file. A duplicate story ID and version is rejected unless the caller explicitly requests replacement; replacement at the same path is atomic and does not affect running games. Changing the author or title of an already-installed version requires a new story version or removal of the old version. Errors identify the source record/field and a suggested correction without returning stack traces or host paths.

Package discovery recognizes regular `.wocstory` files one level below the content root, in author folders; it does not follow symbolic links or scan deeper folders. Installed packages use `<author>/<title>-v<version>.wocstory`; normalized author/title names use bounded lowercase ASCII slugs, built-in stories use `example`, and a missing or unrepresentable author uses `unknown-author`. The author metadata is descriptive and is not an authenticated identity. Collisions between different stories are rejected without overwriting. Invalid or unsupported packages and duplicate ID/version pairs are reported as unavailable and are never offered to `start_game`.

Multiple versions of a story ID can coexist. Updated built-in examples are installed alongside existing versions without replacing them. Starting a game or listing presentation profiles accepts an optional `story_version` and otherwise selects the newest SemVer version. Removing a story requires a version when more than one exists. A game retains its own immutable package copy.

The default content root is `%LOCALAPPDATA%/West of Context/storylines` on Windows and `$XDG_DATA_HOME/west-of-context/storylines` on Linux, falling back to `~/.local/share/west-of-context/storylines`. A command-line option and `WEST_OF_CONTEXT_CONTENT_DIR` environment variable may override the root. The app creates it on demand. Author folder names are generated from sanitized metadata; path separators and symbolic-link folders are not accepted as paths.

### Confirmation

* The same source and assets produce the same canonical package bytes: JSON is serialized consistently and archive entries are sorted with normalized timestamps and permissions.
* The validator reports all independent schema and reference errors with source paths, and rejects unsupported format major versions and unknown state-effect types.
* Preview never changes the library. Successful installation is atomic; failed installation leaves no partial package and preserves any package being replaced.
* Discovery ignores packages in the content root or deeper than one author folder and non-package files, and reports malformed or duplicate packages without making them startable.
* A game started from an installed package owns an immutable validated copy; replacing or removing the installed package does not change that game.
* Package content cannot execute code or read/write outside the content root; tests cover oversized inputs, malformed archives, duplicate paths/keys, and path traversal.
* Check-bearing item-use rules, presentation profiles, spatial relations, and scene perspectives are all supported by the initial 1.0.0 schema; tests cover validation, player-visible projection, and save/load behavior.
* The package-container `format_version` and embedded `story_format_version` are independent. Source import defaults an omitted embedded schema version to the package version; canonical archives write both values explicitly.
* Profile and scene annotations remain presentation-only: client viewpoint selection is not saved or sent as a game action. Tests cover the `author_guidance` UTF-8 byte limit, save/load profile lifecycle, and MCP scene projection.

## Drawbacks

The ZIP container is not directly pleasant to edit, so authors work with the JSON source form and import it. JSON is more verbose than a dedicated narrative language and version 1 intentionally supports only the engine's current structured mechanics. Each additional importer expands parser and validation work and must preserve the data-only security boundary. Local MCP import also creates an input surface that requires strict limits, preview-before-install behavior, and adversarial-input tests.

## Rationale and alternatives

A versioned ZIP package provides one copyable file with optional assets, while ordinary JSON keeps the runtime records inspectable and portable. Separating authoring/import from runtime lets future tools accept Twee, Ink, Yarn, or visual storyboard projects without shipping their interpreters or broadening engine authority. The initial JSON importer matches the existing Go model and needs no scripting runtime. A directory package was rejected because it is less convenient to copy atomically and introduces recursive file/path handling. A custom binary serialization was rejected because it would add tooling and debugging cost without improving the current small data model. Hosted catalogs and embedded stories are deferred because neither is needed for local story ownership.

## Prior art

Interactive-fiction tools commonly separate writer-facing source from a compiled runtime representation. The useful precedent is the authoring/build workflow, not importing another engine's execution model.

* [Twine and Twee 3](https://github.com/iftechfoundation/twine-specs/blob/master/twee-3-specification.md) represent stories as named passages in a human-readable interchange format. Twee supports tags and metadata, and Twine tooling compiles source into a playable artifact. Passage names and a story IFID establish identity independently of source filenames. However, Twine story formats may include JavaScript and CSS passages, and its HTML output is a browser application; neither is suitable as executable or canonical content for this engine. The useful lessons are readable source, portable passage records, explicit story identity, and authoring-tool metadata kept separate from runtime semantics.
* [Ink](https://github.com/inkle/ink) and its editor [Inky](https://github.com/inkle/inky) provide a writer-oriented text language, multi-file authoring, live play/testing, diagnostics, and compilation from `.ink` source into a JSON runtime artifact. Ink supports rich branching, variables, and external function bindings. That flexibility is valuable in narrative-heavy games, but its embedded logic and external calls do not meet this RFC's constraint that installed content be validated data with no package-provided code execution. The useful lessons are the source-to-runtime compilation boundary, stable named story sections, useful validation diagnostics, and testing the story while authoring.
* [Yarn Spinner](https://github.com/YarnSpinnerTool/YarnSpinner) uses a screenplay-like script format with named nodes, dialogue lines, options, jumps, variables, and commands emitted to the host game. This is approachable for dialogue and integrates with visual authoring tools. Commands still require host-side behavior and may invoke arbitrary game-specific functionality, so a Yarn importer would need a strict allowlisted mapping to this engine's structured commands and effects. Its node-oriented dialogue authoring is a possible later importer, not the package runtime contract.
* [Storyboarder](https://github.com/wonderunit/storyboarder) organizes a film or animation story into visual boards/shots and can import a Fountain screenplay. It is useful prior art for visual sequencing, arranging beats, and presenting an at-a-glance storyboard, but its boards are not a rules-bearing interactive-fiction graph and do not define deterministic choices, world state, or validated effects. A future authoring UI could borrow its visual overview; its project format should not define this package format.

These precedents support a strict distinction between (1) editable authoring sources and importers, (2) a small declarative canonical runtime schema, and (3) optional authoring/editor metadata. The canonical package must remain data-only and must map every state-changing effect to an engine-defined operation. Source compatibility should be added through separate importers rather than by expanding the runtime to interpret each source language. This review covers the cited projects' public specifications and documentation, not an exhaustive survey. Reviewed 2026-09-30.

## Unresolved questions

No architectural questions remain for version 1. Implementation must preserve the package, compatibility, validation, discovery, and security contracts above. Future source importers and a visual authoring/storyboard UI require separate proposals and conformance tests; they are not prerequisites for the first JSON package implementation.

## Future possibilities

Validated packages could support community-authored stories, curated collections, content sharing, alternate languages, and optional art or audio packs without changing the authoritative engine. A visual graph editor could borrow Storyboarder's at-a-glance sequencing and preview ideas, while editing the same validated JSON source; it must not create a second runtime format. Twee, Ink, and Yarn importers can be proposed individually once their safe mappings to the v1 typed model are defined.


## Related records

- [ADR 0002: Accept Structured Commands and Keep Game State Authoritative](../adr/0002-structured-command-input-and-authoritative-game-state.md)
- [RFC 0013: Story Authoring Workflow and Tools](0013-story-authoring-workflow-and-tools.md)
- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0002: Determinism, Rules Engine, and Anti-Cheat](0002-determinism-rules-engine-and-anti-cheat.md)
- [RFC 0003: Player-System Interpretation and Presentation](0003-narration-layer-and-llm-agnostic-player-interface.md)
- [RFC 0005: Scene Descriptor Schema and Rendering Pipeline](0005-scene-descriptor-schema-and-rendering-pipeline.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)