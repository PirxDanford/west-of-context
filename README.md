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

The app opens its MCP connection dashboard and listens on loopback by default. Its HTML, CSS, and JavaScript are embedded in the executable; the app does not expose a web UI or load remote assets. Windows requires the WebView2 runtime. Linux builds require the Wails GTK and WebKit development dependencies. Closing the window stops the listener but keeps locally saved games.

### Connect from VS Code

Launch the desktop app, then use **Copy setup** on the connection dashboard and add the copied HTTP MCP configuration in VS Code. The setup includes the local endpoint and bearer `Authorization` header. Treat it as a secret; rotating the pairing token invalidates previously copied configurations. LAN access is optional, authenticated, and uses unencrypted HTTP, so enable it only on a trusted local network and never expose the port publicly.

For headless development or automation, pass `-mcp-only` to run the stdio MCP server without opening the desktop window:

```powershell
go run ./cmd/west-of-context -mcp-only
```

The app installs the built-in **Demo Story**, the steampunk escape room **The Brassbound Escape**, the hard-SF rescue **Decay Orbit** (with fact-check links) and the high-fantasy epic **The Dawnbell of Ysmere** on first launch. Story packages live in `%LOCALAPPDATA%/West of Context/storylines` on Windows and `$XDG_DATA_HOME/west-of-context/storylines` on Linux (falling back to `~/.local/share/west-of-context/storylines`). Set `WEST_OF_CONTEXT_CONTENT_DIR` or pass `-content-dir <path>` to choose another location. MCP tools list installed storylines, preview JSON imports without changing the library, explicitly install or remove packages, and start games from installed story IDs. Imports accept bounded PNG/JPEG assets and are validated before installation. A source directory with `source.json` and its referenced `assets/` can also be installed from the command line:

```powershell
go run ./cmd/west-of-context -install-story-dir .\my-story
```

Pass `-replace-story` to explicitly replace an installed package with the same story ID.

## Create Stories

Build and launch the separate desktop authoring app:

```powershell
go build -tags production -o west-of-context-story-author.exe ./cmd/west-of-context-story-author
.\west-of-context-story-author.exe
```

The app creates and edits `.wocstory` packages with guided forms and a scene map. It validates stories, exports packages, adds them to the game library while the game is closed, and launches playtests in the game app without changing saved games. When prompted to playtest, choose the built `west-of-context.exe`.

The native window is display-only: MCP tools start/select games, execute gameplay actions, and switch between game and library views. A client can show a PNG or JPEG through `display_game_image` (by absolute local `image_path`, or base64 as a fallback), provide SVG markup to `display_game_svg`, or play a base64 WAV, Ogg Vorbis, or MP3 clip through `play_game_audio`; media is bound to the current game ID and state revision. SVG is rasterized to PNG for display. Other tools list games, fetch current context, manage presentation preferences, inspect numbered action history, and stop audio playback. Read-only scene, inventory, character-sheet, and journal resources are scoped to an explicit game ID.

Game state is automatically saved locally after starting a game and after each game action or option change. Saves are stored as one JSON snapshot per game in `%LOCALAPPDATA%/West of Context/games` on Windows and `$XDG_DATA_HOME/west-of-context/games` on Linux (falling back to `~/.local/share/west-of-context/games`). The save directory is a `games` sibling of the configured storyline directory, so `-content-dir` or `WEST_OF_CONTEXT_CONTENT_DIR` also relocates local saves. Games are restored on startup with their local game IDs preserved. Portable save/export/import remain available separately through RFC 0006's `save_game` and `load_game` tools. Artwork and audio are authored by the MCP client; the game validates raster uploads, rasterizes client-supplied SVG for display, and decodes supported audio for native playback.
