# RFC 0014: Game-in-Game Narratives and Puzzle Resolution

Status: Implemented
Author: Project contributors  
Date: 2026-10-31

## Summary

Define the agreed direction for games, puzzles, discovered maps, and narrator roles inside a story. The game remains authoritative: the narrator can help the player, but it cannot decide puzzle results or change game state by itself.

Implementation: [puzzle.go](../../internal/game/puzzle.go) defines the validated puzzle model and engine actions; [discovery.go](../../internal/game/discovery.go) reconstructs the discovered map from saved action history. The authoring app edits puzzles and warns about path-closure penalties. The game app and MCP expose player-safe views and actions.

## Motivation

Story authors may want a story to contain a game, a riddle, or a machine that appears to speak as the player's AI narrator. They may also want a complex, interconnected world where the player or narrator builds a map by discovering places and finds useful items. The current model describes the complete place-and-exit graph, fixed dialogue, item pickup and rewards, item uses, checks, quest flags, and gated exits. During play the engine exposes the current place and its exits, but does not store a separate discovered map or evaluate authored puzzle answers.

These distinctions matter because the narrator is an external AI client and the engine is authoritative. If the narrator claims that an answer opened a door, the engine must either record an allowed state change or reject the action. Likewise, an authoring tool may know the entire map, but a player-facing narrator should not reveal undiscovered places merely because they exist in the package. Story prose alone cannot safely or reliably make the engine accept a new outcome or maintain exploration state.

## Guide-level explanation

Authors need a clear way to tell apart:

- **Narrative puzzle:** a challenge described and discussed in prose. The engine does not evaluate a free-text answer or change game state because the narrator says it is solved.
- **Mechanically resolved puzzle:** a challenge whose answers, result, and effects are checked by the engine.
- **Game within a game:** a fictional game or puzzle that is part of the story and uses the same authoritative game state. It does not create a second engine instance or nested game state.
- **Authored map:** the complete graph of locations and exits defined in the story package.
- **Discovered map:** the subset of places and connections the player has learned during play.

The story may portray an in-world machine as the player's game master or narrator. The engine cannot identify which external AI is narrating, inspect its identity, merge minds with it, or change the AI tool itself. Such events can be presented as story outcomes, but they are not external system effects.

The story may define a large graph with loops and gated exits. The discovered map belongs to the game, survives saving and loading through action history, and contains only information exposed during play.

## Current constraints

The current story schema and engine support:

- Locations connected by named exits, with exits gated by quest flags.
- Visible entities with descriptions and fixed dialogue topics and responses.
- Starting inventory, character attributes and status, journal facts, and declared quest flags.
- Explicitly picking up an item from a visible character or object.
- Item-use rules on visible entities, optionally gated by flags or a skill check, that can consume an item, add a journal fact, set a quest flag, and emit a stable event ID.
- Story-authored events that can grant items once per game, in addition to presentation-profile transitions.

The current model does not provide:

- General event-driven exit closure beyond puzzle failure penalties.
- Arbitrary conditional dialogue or arbitrary choice effects.
- Story-supplied scripts, expressions, or executable code.
- A player appearance field or a way for story content to transform the external narrator.
- A way for the engine to discover which AI tool is acting as narrator.

The current scene exposes exit directions, including locked exits, but hides an unvisited destination's ID and name.

## Scope

- Define how player-authored puzzles relate to the engine's authoritative action and state model.
- Define how an AI narrator can relay player input without deciding an answer or silently creating state changes.
- Define what a “game within a game” means for story content, game state, and playtesting.
- Define an engine-owned discovered map without exposing unobserved parts of the authored graph.
- Define the product direction for puzzle progress, hints, failed attempts, and branching outcomes.
- Clarify which transformations and narrator interactions are narrative-only and which would require new engine state.
- Establish authoring and validation guidance so AI tools do not invent unsupported mechanics.

## Non-goals

- Introducing executable scripts or allowing story packages to call external services.
- Replacing the current engine-authority boundary with free-form AI-controlled state.
- Requiring an AI provider or making the game identify, inspect, or control the narrator.
- Changing RFC 0007's package security and validation rules.

## Design principles

1. **Keep state authoritative.** Every consequential state change must be accepted and recorded by the engine, not asserted only by narrator prose.
2. **Make narrative and mechanics legible.** Authors and players should be able to tell whether a puzzle is prose-only or has an engine-enforced solution.
3. **Keep story data non-executable.** Any future puzzle representation must remain within a reviewed, validated data model unless a separate proposal changes that boundary.
4. **Do not assume narrator identity.** An in-world character may address or resemble the narrator, but the engine must not claim to know which AI tool is in use.
5. **Make outcomes testable.** Puzzle success, failure, retries, and state effects need deterministic validation and useful playtest coverage.
6. **Keep unsupported features explicit.** Authoring guidance should describe what is possible today and avoid implying that free-form prose can grant game mechanics.

## Agreed product direction

- **Answers:** Authors can provide choices or accepted written answers, including alternative correct answers. The engine checks answers deterministically, ignoring capitalization and whitespace at the beginning and end. The narrator can relay and explain an answer, but cannot declare it correct or trigger a consequence by narration alone.
- **Consequences:** Reuse existing engine effects such as quest flags, journal facts, and item rewards where possible. Do not introduce general-purpose scripts. A permanently closed path is an allowed author-configurable penalty, but closing an already-open exit requires new engine support.
- **Attempts and hints:** Attempts are unlimited and have no penalty by default. Authors can set attempt limits and penalties, including when and how a path closes. Hints are available only when the author enables them; the author chooses how they are delivered, including by player request or an automatic trigger. Puzzle outcomes and effects must be engine-authoritative and testable.
- **Lockout warnings:** The authoring tool warns when it can detect that a configured penalty could make the story unwinnable, but allows the author to keep it. Detection is not guaranteed to find every possible lockout.
- **Games within stories:** A fictional game uses the same game state as the enclosing story; it is not a separate nested game.
- **Discovered map:** The engine owns and saves the map of places and exits exposed to the player. The player and narrator can access it without receiving unobserved locations or connections from the authored graph. An observed exit can be shown before it is traversed, but the name and ID of its destination are hidden in all player- and narrator-facing game views until that destination has been visited.
- **Puzzle spoilers:** Game views can show the puzzle and its choices, but must not identify correct answers before an attempt. An attempt can report its own result without revealing other correct answers. Hints are shown only when their author-configured trigger reveals them; an automatic trigger is an intentional reveal. The game cannot guarantee secrecy if an external AI can read the story package directly, or if author-written visible text itself gives away an answer or destination.
- **Transformations:** Appearance and identity changes remain narrative descriptions for now. An in-world character cannot identify or transform the actual external AI tool.
- **Authoring and testing:** Clearly distinguish narrative-only puzzles from engine-checked ones. Provide an isolated way for authors to try answers and see the resulting engine effects without changing their real saves.

### Implemented contract

Story schema 1.2.0 adds `puzzles` to locations. Each puzzle has an `id`, `prompt`, optional `choices`, `accepted_answers`, `success_outcome`, and `failure_outcome`. Optional success effects are a declared `quest_flag`, `journal_fact`, and `event_id` (including one-time event item grants). A zero `attempt_limit` means unlimited. `hint_trigger` is either `request` or `after_attempts`; automatic hints require a `hint_after` failure count. `close_exit` names a location and direction and `close_after` gives the failure count at which that exit permanently closes. Missing hints and penalties have no effect. Answers are compared case-insensitively after trimming surrounding whitespace; choices must include each accepted answer.

`answer_puzzle` and `request_puzzle_hint` are MCP actions. Incorrect answers are applied attempts, not invalid commands; malformed choices, unavailable puzzles, and exhausted limits are rejected without consuming attempts. Success effects happen once. Progress and revealed hints survive saves; a correct answer does not count towards failure penalties.

`get_game_context` returns the discovered map and current visible puzzles, without correct-answer markers or unrevealed hints. Initial and historical replay scenes use knowledge available at that point. The game window displays the discovered map; isolated authoring playtests also provide movement, puzzle answers, and requested hints. Authoring Playtest uses a temporary library and game. The authoring warning flags every configured path closure as a possible lockout; it does not prove a story is unwinnable or detect all lockouts.

These are spoiler-reduction features, not secrecy guarantees: story packages and portable saves contain the full story and may be read directly by external tools.

## Unresolved questions

No product questions are currently identified.

## Decisions from the story-authoring exercise

- Picking up an item is an explicit action on a visible object. A successful pickup adds the item to inventory once; the object remains visible, but is no longer offered as available to pick up.
- A story may attach item grants to a declared event. Each event's grants are applied at most once per game, even if its trigger is reached again. The fired-event state is saved with the game.
- Event grants are limited to adding declared item IDs; this does not introduce scripts or arbitrary state mutation. They can be triggered by supported story events such as entering a location, picking up an item, or successfully using an item. A cutscene without one of these existing triggers remains narrative-only.
- Initial item discovery and event rewards are both engine-authoritative. Narration alone cannot add an item.

## Initial direction from the story-authoring exercise

The first example story uses a complex, interconnected authored location graph and gradual discovery. It uses explicit item pickup, one-time event grants, and supported item/object interactions. Its in-world machine may represent the player's AI narrator in the fiction, and the ending may describe a mind-merging transformation, but neither identifies or changes the external AI tool.

## Related records

- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0002: Determinism, Rules Engine, and Anti-Cheat](0002-determinism-rules-engine-and-anti-cheat.md)
- [RFC 0003: Narration Layer and LLM-Agnostic Player Interface](0003-narration-layer-and-llm-agnostic-player-interface.md)
- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)
- [RFC 0013: Story Authoring Workflow and Tools](0013-story-authoring-workflow-and-tools.md)
