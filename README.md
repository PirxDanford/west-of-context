# West of Context

> **MCP: Mostly Controlled Plot.** Zork gave us “West of House”; we head “West of Context,” where an LLM can lose the plot without even reaching the maze. Here, the engine keeps the map and the facts: the model may spin the tale, but it cannot rewrite what happened.

West of Context is a modular, turn-based text adventure played through the Model Context Protocol (MCP), a standard way for AI models to call tools and work with structured data. The MCP game engine owns the world and resolves every action, so the game can work with any MCP-capable LLM, including small local models. Images, video, and audio can be added through optional rendering integrations, but the complete core adventure remains text-only.

## Why MCP?

An adventure already unfolds in turns: the player expresses an intent, the game resolves it, and the next situation is presented. MCP gives an LLM a direct, structured way to inspect the game and request actions through tools, while keeping the interface independent of any one model or provider. That makes the same engine usable with hosted models, local models, and other MCP-capable clients.

## Design Principles

- **The engine is authoritative.** Game state and rule outcomes live in the MCP server, not in the model's conversation or hidden reasoning.
- **The LLM narrates and interprets.** It can understand player intent and describe outcomes, but it cannot change what the engine decided.
- **Rules are deterministic where they need to be.** The engine validates actions and controls consequential outcomes; the exact treatment of randomness and replay is still under design.
- **Rendering is modular and optional.** An independent renderer may turn a scene description into media, but rendering never gates play or changes game state.

## Architecture

```text
Player
  |
  v
Narration Layer (any MCP-capable LLM)
  |  interprets intent / presents outcome
  v
Game State Engine (MCP server)
  |  authoritative state and rules
  +----> Narration Layer (structured result)
  |
  +----> Rendering Layer (pluggable, optional)
          images, video, audio, and other presentation
```

The engine is the source of truth. The narrator turns player input into engine requests and engine results into clear prose. A renderer can consume an engine-provided scene description; without one, the text adventure still works.

## Run the Core

Requires Go 1.27 or later. Build and launch the native desktop app; the Wails window and Streamable HTTP MCP server share the same game engine:

```powershell
go build -tags production -o west-of-context.exe ./cmd/west-of-context
.\west-of-context.exe
```

For session video export, also build the Rust replay encoder with `cargo build --release --locked --manifest-path .\tools\replay-encoder\Cargo.toml`. The app finds it in the repository's `tools\replay-encoder\target\release` directory, or beside `west-of-context.exe` when distributing the app. A packaged Windows build must include both executables.

The game, MCP server, story author, and replay encoder share the product version in `internal/game/VERSION`. Run either desktop executable with `-version`, or the replay encoder with `--version`, to display it.

The app opens its MCP connection dashboard and listens on loopback by default. Its HTML, CSS, and JavaScript are embedded in the executable; the app does not expose a web UI or load remote assets. Windows requires the WebView2 runtime. Linux builds require the Wails GTK and WebKit development dependencies. Closing the window stops the listener but keeps locally saved games.

Use **Report issue** in the top-right of the game window to review an on-demand diagnostic report and optionally copy it into a public GitHub bug report. The app does not collect background telemetry or submit issues automatically.

### Connect from VS Code

Launch the desktop app, then use **Copy setup** on the connection dashboard and add the copied HTTP MCP configuration in VS Code. The setup includes the local endpoint and bearer `Authorization` header. Treat it as a secret; rotating or revoking the pairing token invalidates previously copied configurations.

The first local address is admitted automatically. A nonlocal address, or a different address taking over, requires approval in the game window. This is an address rule, not verified client identity: clients sharing an address cannot be distinguished. The listener works with IPv4, IPv6, or both, and prefers IPv6 for connection setup when available. LAN access is opt-in and accepts private or link-local addresses only. It uses unencrypted HTTP, so the token and game data can be intercepted even before approval. Enable it only on a trusted local network and never expose the port publicly.

For headless development or automation, pass `-mcp-only` to run the stdio MCP server without opening the desktop window:

```powershell
go run ./cmd/west-of-context -mcp-only
```

When the desktop app owns the library, stdio connects through its protected local bridge using the virtual address `127.0.0.1`; switching from a different selected address, including IPv6 loopback, requires approval. If another process owns the library and no bridge is available, stdio fails rather than opening a second writer. The bridge and HTTP pairing require the OS credential store.

The app installs the built-in **Demo Story**, the steampunk escape room **The Brassbound Escape**, the hard-SF rescue **Decay Orbit** (with fact-check links) and the high-fantasy epic **The Dawnbell of Ysmere**. Updated built-in versions are installed alongside older versions without replacing them; new games select the latest version unless another is requested. The separate **The Brass Meridian** example package can be installed from the `examples` folder. Story packages live in `%LOCALAPPDATA%/West of Context/storylines` on Windows and `$XDG_DATA_HOME/west-of-context/storylines` on Linux (falling back to `~/.local/share/west-of-context/storylines`). Set `WEST_OF_CONTEXT_CONTENT_DIR` or pass `-content-dir <path>` to choose another location. MCP clients can list installed storylines and start games from installed story IDs. Previewing JSON imports and installing or removing packages are available only through local stdio, including the desktop bridge. Imports accept bounded PNG/JPEG assets and are validated before installation. A source directory with `source.json` and its referenced `assets/` can also be installed from the command line when the library is not in use:

```powershell
go run ./cmd/west-of-context -install-story-dir .\my-story
```

Installed files use `author\story-title-v1.0.0.wocstory` names. Built-in stories use the `example` folder; packages without an author use `unknown-author`. Different versions can coexist. MCP clients can specify `story_version` when starting a game or listing presentation profiles; otherwise the newest version is used. Removing a story requires a version when several are installed. Name collisions between different stories are rejected; change the title or author to resolve them.

Pass `-replace-story` to explicitly replace the same story ID and version. If its title or author changes, use a new version; replacing an existing version under a different filename is rejected.

## Tests

GitHub Actions runs the Go, frontend JavaScript, and replay encoder tests on Windows for pushes and pull requests. To run the same checks locally with Go, Node.js 24, and Rust installed:

```powershell
go test ./...
go test -tags production ./...
node --test internal\gameui\frontend_test.js internal\storyauthor\frontend_test.js
cargo test --locked --manifest-path tools\replay-encoder\Cargo.toml
```

Native WebView and other opt-in integration checks remain separate release validation steps.

## Create Stories

Build and launch the separate desktop authoring app:

```powershell
go build -tags production -o west-of-context-story-author.exe ./cmd/west-of-context-story-author
.\west-of-context-story-author.exe
```

The app creates and edits `.wocstory` packages with guided forms and an automatically arranged scene map. Use **Preview scene** for a draft view, **AI authoring help** for copyable instructions, **Readme** for this document, or **Playtest** to try engine actions in an isolated game. Drafts open and save in the `authoring` folder beside `storylines` by default; saving and exporting cannot write into the installed library. Use **Add to game** to install a validated package, including while the game is closed. When prompted to playtest, choose the built `west-of-context.exe`. Playtests use a temporary library and temporary saved games.

Add engine-checked puzzles to a scene with accepted answers, optional choices, hints, attempt limits, and effects. Answers ignore case and surrounding whitespace. Defaults are unlimited attempts and no hints or penalties. A failure penalty can permanently close a chosen exit; the app warns that this may make the story unwinnable. Playtest both successes and failures. Prose-only puzzles do not change game state.

The authoring app validates packages before saving, exporting, installing, or playtesting. Resolve reported issues before those actions; saving an invalid draft is not supported.

MCP tools start/select games, execute gameplay actions, and switch between game and library views. The native game window displays the discovered map; in an isolated authoring playtest it also offers movement, puzzle answers, and enabled hints. A client can show a PNG or JPEG through `display_game_image` (by absolute local `image_path`, or base64 as a fallback), provide SVG markup to `display_game_svg`, or play a base64 WAV, Ogg Vorbis, or MP3 clip through `play_game_audio`; media is bound to the current game ID and state revision. Nonlocal clients must send image data rather than server-local file paths. SVG is rasterized to PNG for display. Other tools list games, fetch current context, manage presentation preferences, inspect numbered action history, and stop audio playback. Read-only scene, inventory, character-sheet, and journal resources are scoped to an explicit game ID.

The discovered map and current scene hide destination names and IDs until visited. Puzzle solutions and unrevealed hints are omitted from game views. These are not secrecy guarantees: story packages and portable saves contain the full story.

Game state is automatically saved locally after starting a game and after each game action or option change. Saves are stored as one JSON snapshot per game in `%LOCALAPPDATA%/West of Context/games` on Windows and `$XDG_DATA_HOME/west-of-context/games` on Linux (falling back to `~/.local/share/west-of-context/games`). The save directory is a `games` sibling of the configured storyline directory, so `-content-dir` or `WEST_OF_CONTEXT_CONTENT_DIR` also relocates local saves. Games are restored on startup with their local game IDs preserved. Portable save/export/import remain available separately through RFC 0006's `save_game` and `load_game` tools. Artwork and audio are authored by the MCP client; the game validates raster uploads, rasterizes client-supplied SVG for display, and decodes supported audio for native playback.

Use **Export session video** to choose a saved game, review its replay and saved audio, set pacing and volume, and save a local MP4. The review uses a fixed snapshot; actions taken afterward are not included. Replay uses the game's play view, expanding scrollable text and fitting it into the video. Saved client-provided media may contain private information or spoilers, so review it before sharing. External client conversations and narration that were not saved as accepted media cannot appear in the video. Export never uploads the video.

## Responsible Story Content

Authors are responsible for the stories, assets, and guidance they create or share. Treat sensitive and mature themes responsibly, respect other people's rights, and comply with applicable laws and distribution rules. Do not create or distribute illegal material. A mature label is not permission to disregard those responsibilities.

The player's chosen AI and rendering tools decide how they interpret and depict a story, and players and service providers are responsible for their own choices and use of those tools. Even neutral wording can be rendered unexpectedly or in a way the author did not intend. That does not excuse an author from responsibility for their own content or audience recommendations. Neither the game nor the author can guarantee what an external AI will generate.

Stories with no author assessment are **unrated: treat as mature**. In the authoring app's **Story settings > Age assessments**, an author can voluntarily assess a story for younger audiences using a custom minimum age or one or more reference systems. By doing so, the author takes responsibility for that assessment; players and caregivers should use their own judgment. These assessments are unverified, are not official ratings or guarantees of safety, and do not verify a player's age or restrict access. An unassessed reference system should also be treated as mature. Story listing and start responses include the advisory, but an external AI client controls whether it shows it.

The app offers reference brackets for [PEGI](https://pegi.info/), [ESRB](https://www.esrb.org/ratings-guide/), [ClassInd](https://www.gov.br/mj/pt-br/assuntos/seus-direitos/classificacao), and [Australian Classification](https://www.classification.gov.au/classification-ratings/what-are-ratings). A comparison against these systems does not grant their certification or permit use of their official marks. Requirements vary by jurisdiction and distribution platform.

There is no single official rating valid everywhere. [IARC](https://globalratings.com/faq/) can issue regional ratings through participating digital storefronts, but its questionnaire is not available independently of those storefronts, and official IARC ratings generally cannot be displayed on unlicensed platforms. A local story's self-assessment is not an IARC rating.

## License and Your Creations

The project code, documentation, and example story package are licensed under the [Apache License 2.0](LICENSE), unless otherwise stated. The four built-in example stories in [internal/storylib/defaults](internal/storylib/defaults/) are dedicated under [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/), as stated in their metadata. Third-party dependencies have their own licenses.

You may use, share, and sell your own stories and exports, including replay videos, and choose the license for content you have the right to license. Using West of Context does not require you to license your independent creations under Apache 2.0 or pay the project royalties. If your creation includes someone else's story, artwork, audio, or other material, you must have the necessary rights and follow its applicable terms. Third-party service terms and codec patents may also impose separate requirements.
