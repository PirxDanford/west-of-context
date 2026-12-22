# RFC 0013: Story Authoring Workflow and Tools

Status: Draft  
Author: Project contributors  
Date: 2026-10-31

## Summary

Define an approachable workflow for game users to create, edit, validate, preview, export, and install stories. Authors use the same `.wocstory` package format that the game installs; they do not need a separate authoring-project format. The authoring app uses the story model and validation rules defined by [RFC 0007](0007-storyline-content-packs-and-discovery.md).

The first tool will be a separate desktop app with guided editing forms and a visual map of scenes and choices. It will support the game's current story features, add stories to the game even while the game app is closed, launch test runs in the game app, and export `.wocstory` files for sharing. Authors can start from an empty story or choose a branching, exploration, quest, or items-and-checks starter. The app will provide copyable, project-specific instructions that an author can paste into their preferred AI tool to create a dedicated story-authoring agent. Importing other authoring formats is deferred.

## Motivation

RFC 0007 defines the story package and its validation and installation rules, but not a user-facing way to author stories. Authors need a tool to create and revise a package, understand supported mechanics, catch errors, and preview the story. They should not need to clone the project, install development tools, or edit internal JSON.

All authoring operations use the same `.wocstory` format and validation pipeline as the game. The authoring app must not create a competing story format or bypass validation.

## Guide-level explanation

An author creates or opens a `.wocstory` package in the separate authoring app. The app explains supported story concepts, validates changes, and previews the result. Authors can explicitly export a package for sharing or add it to the game's library.

The app installs a validated package into the game's library even when the game app is closed. To playtest, it launches a temporary test game in the main game app. Saving or previewing does not silently install or replace a package.

Here, opening a story means opening a `.wocstory` package in the authoring app. Adding a package to the game library is a separate explicit action. Importing other authoring formats is out of scope for the first version.


## Reference-level explanation

### Scope

- Define an end-user workflow for creating and editing `.wocstory` packages, validating and previewing stories, exporting packages, and installing them without developer setup.
- Specify a separate desktop authoring app with guided forms, a visual scene map, support for the game's current story features, and test runs launched in the game app.
- Establish that the authoring app uses the RFC 0007 story model, validation rules, and package builder without exposing internal implementation details as a user prerequisite.
- Define how the authoring app opens, saves, exports, validates, previews, tests, and installs `.wocstory` packages.
- Define actionable validation feedback and safeguards against accidentally replacing installed stories.

### Non-goals

- Changing the canonical package or story schema, package security model, or runtime behavior in RFC 0007.
- Importing stories from formats other than `.wocstory` in the first version.
- Integrating or hosting an AI model in the authoring app.
- Adding a scripting language or allowing story content to execute code in the game.
- Selecting a particular desktop framework or implementation design.
- Defining a public story catalog, sharing service, or remote installation mechanism.

### Agreed product direction

The first authoring tool will be a separate desktop app, not a contributor-only workflow or a feature that requires editing JSON. It will support the game's full current story model and provide both guided forms and a visual map of scenes and choices. Authors should be able to use it both to add a story to the game and to export a `.wocstory` file for sharing or later installation. The first version will not import from other story-authoring formats.

The authoring app must be able to add stories to the game's library even when the game app is closed. Authors will playtest by launching a temporary test game in the main game app. AI authoring guidance is copyable context for an author's preferred AI tool; the app does not connect to or host AI services. Importing other authoring formats is deferred.

The tool must use RFC 0007's story model, validator, and package builder. The `.wocstory` file is both the author's import/export format and the game's installable package.

When creating a story, the author can start with an empty story or choose a valid `.wocstory` starter: branching, exploration, quest, or items and checks. Each starter can be edited in the app.

### Product requirements

1. **Use `.wocstory` throughout.** Authors create, open, save, import, and export the same package format that the game installs. Do not require a separate project format or manual JSON editing.
2. **Support the full current story model.** Authors can edit every story feature supported by the game when the authoring app is built.
3. **Offer two editing views.** Provide guided forms and a visual map of scenes and choices.
4. **Reuse RFC 0007's package pipeline.** Validate and build packages using the same rules as the game.
5. **Make actions explicit.** Saving, exporting, playtesting, and installing are distinct actions. Do not replace an installed package without clear confirmation.
6. **Work independently of the game process.** The authoring app can install a validated story even while the game is closed.
7. **Playtest in the game.** Launch a temporary test game in the main game app; do not modify installed stories or saved games during a test.
8. **Provide AI authoring guidance without an AI integration.** Authors can copy project-specific instructions into their preferred AI tool to create a dedicated story-authoring agent. The authoring app does not host a model or require a particular AI provider.
9. **Offer five starting points.** “New story” offers an empty story and four editable starters: branching, exploration, quest, and items and checks.
10. **Defer other authoring formats.** The first version opens and exports `.wocstory` packages only.

The first version should let a user without development experience create or open a story, correct validation problems, preview it, and either add it to the game or export it as a package.

### Authoring workflow requirements

- A new story starts empty or from one of the four starters; an existing `.wocstory` package can be opened and edited.
- The `.wocstory` package contains the story and its package-local assets and is the file authors share, open, export, and install.
- Drafts live in an `authoring` folder beside the game's `storylines` and `games` folders (for example `%LOCALAPPDATA%/West of Context/authoring` on Windows). The authoring app opens and saves there by default; `storylines` remains the installed library and is only written by the explicit install action.
- Exported package filenames should be readable and include the story title and content version (for example, `the-brass-meridian-v1.0.0.wocstory`). The package's stable story ID remains in its manifest; it does not need to be repeated in the filename.
- Validation is available before installation and reports actionable field or source paths without requiring authors to inspect implementation internals.
- Preview and playtesting do not modify an installed package or a running game's immutable story copy.
- Saving an unchanged story produces a deterministic package, consistent with RFC 0007.
- Adding a story to the game and exporting a package are separate explicit actions. Saving or previewing a story must not silently install it or replace an installed package.
- The authoring app can install a validated package into the game's library while the game app is closed.
- Playtesting starts a temporary game in the main game app and does not change installed content or a user's saved games.
- Any story loaded by the authoring app receives the same validation and security treatment as any other package.
- The authoring app presents useful validation feedback so authors can correct errors in the editor.
- The authoring app provides copyable instructions for creating an AI story-authoring agent. The instructions describe the current package format, supported story mechanics, validation workflow, and boundaries; they must not imply that unsupported mechanics or arbitrary story code can run. They distinguish the complete authoring map from the locations a player and narrator have discovered during play, and explain explicit item pickup plus once-per-game item grants from supported story events.
- AI-created content is an editable proposal. It must still be opened and validated as a `.wocstory` package before it can be installed or playtested; the app does not install or replace content as an AI side effect.

### App and game integration

A separate authoring app uses the shared validation, preview, package generation, and installation operations rather than reimplementing their rules. It opens and exports `.wocstory` packages and can add them to the game's library when the game app is closed. It also offers a copyable, project-specific AI-agent setup guide. Authors choose and use their own AI tool; no AI account, model connection, or automated agent execution is required by the app.

## Drawbacks

A separate desktop app requires product and maintenance effort. Supporting both guided forms and a visual map for the full current story model adds interface and testing complexity. Direct installation requires a reliable way to access the game's library, and playtesting requires a safe way to launch temporary game sessions.

## Rationale and alternatives

Using `.wocstory` as both the authoring app's open/export format and the game's installable package avoids a second user-facing story format. Reusing the existing validator keeps edited packages within the same safety and compatibility rules as stories installed today.

Copyable AI guidance helps an author configure an agent without coupling the authoring app to a model provider. The guidance must stay aligned with the actual versioned story schema and explain where the engine enforces mechanics versus where content is narrative only. A built-in AI integration and other-format importers are not part of this proposal.

## Prior art

RFC 0007 discusses Twine/Twee, Ink/Inky, Yarn Spinner, and Storyboarder. Their useful lessons include readable source, compilation to a runtime representation, diagnostics, testing during authoring, and visual story overviews. Their executable scripting, host commands, or project models are not adopted as the canonical runtime contract.

## Unresolved questions

The product direction is to provide copyable instructions for an author to create a dedicated story-authoring agent in their chosen AI tool, without integrating that tool into the app. Implementation must decide how the guide is presented and maintained so it stays synchronized with supported story mechanics and package versions. The `.wocstory` format remains the user-facing open/export format; whether visual-map layout needs stored editor metadata can be decided during implementation.

## Future possibilities

Future versions could add in-app AI integrations, importers for other authoring formats, localization workflows, or collaborative review. They should continue to use `.wocstory` for content installed by the game.

## Related records

- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)
- [RFC 0008: Game Application Shell and Player Interface](0008-game-application-shell-and-player-interface.md)
- [RFC 0014: Game-in-Game Narratives and Puzzle Resolution](0014-game-in-game-narratives-and-puzzle-resolution.md)
