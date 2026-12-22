# RFC 0014: Game-in-Game Narratives and Puzzle Resolution

Status: Draft  
Author: Project contributors  
Date: 2026-10-31

## Summary

Explore how West of Context should represent games, puzzles, maps, inventory, and narrator roles that exist inside a story. The central design question is how an AI narrator can help a player explore an interconnected world and solve an open-ended puzzle while keeping discoveries, consequential game state, and spoilers understandable and testable.

This RFC does not add a puzzle mechanic or change the current story schema. It defines the questions that must be resolved before such mechanics are proposed. Until then, authors should build stories from the existing supported mechanics and keep unsupported effects in narrative prose only.

## Motivation

Story authors may want a story to contain a game, a riddle, or a machine that appears to speak as the player's AI narrator. They may also want a complex, interconnected world where the player or narrator builds a map by discovering places and finds useful items. A story-authoring exercise surfaced concrete boundaries: the current package model can describe the complete place-and-exit graph, fixed dialogue, a starting inventory, item uses, checks, quest flags, and gated exits, but play exposes only the current place and its exits. The engine does not track a separate discovered map, add items to inventory during play, evaluate arbitrary puzzle answers, or apply arbitrary state-changing choices.

These distinctions matter because the narrator is an external AI client and the engine is authoritative. If the narrator claims that an answer opened a door, the engine must either record an allowed state change or reject the action. Likewise, an authoring tool may know the entire map, but a player-facing narrator should not reveal undiscovered places merely because they exist in the package. Story prose alone cannot safely or reliably make the engine accept a new outcome or maintain exploration state.

## Guide-level explanation

Authors need a clear way to tell apart:

- **Narrative puzzle:** a challenge described and discussed in prose. The engine does not evaluate a free-text answer or change game state because the narrator says it is solved.
- **Mechanically resolved puzzle:** a challenge whose successful action and effects are represented by supported engine records, such as using an inventory item on a visible entity to set a declared quest flag.
- **Game within a game:** a fictional game or puzzle that is part of the story. This does not automatically create a second engine instance or a separate set of authoritative game state.
- **Authored map:** the complete graph of locations and exits defined in the story package.
- **Discovered map:** the subset of places and connections the player has learned during play. The current engine does not store or expose this as a separate map.

The story may portray an in-world machine as the player's game master or narrator. The engine cannot identify which external AI is narrating, inspect its identity, merge minds with it, or change the AI tool itself. Such events can be presented as story outcomes, but they are not external system effects.

The story may define a large graph with loops and gated exits. During play, the narrator can only build a discovered map from places and exits it has actually observed; the current engine does not guarantee that the narrator retains or presents that map.

## Current constraints

The current story schema and engine support:

- Locations connected by named exits, with exits gated by quest flags.
- Visible entities with descriptions and fixed dialogue topics and responses.
- Starting inventory, character attributes and status, journal facts, and declared quest flags.
- Explicitly picking up an item from a visible character or object.
- Item-use rules on visible entities, optionally gated by flags or a skill check, that can consume an item, add a journal fact, set a quest flag, and emit a stable event ID.
- Story-authored events that can grant items once per game, in addition to presentation-profile transitions.

The current model does not provide:

- Free-text answer validation for riddles or custom puzzle inputs.
- Arbitrary conditional dialogue or arbitrary choice effects.
- Story-supplied scripts, expressions, or executable code.
- A player appearance field or a way for story content to transform the external narrator.
- A way for the engine to discover which AI tool is acting as narrator.

These are constraints of the current implementation, not decisions that this RFC settles for future versions.

## Scope

- Define how player-authored puzzles relate to the engine's authoritative action and state model.
- Explore how an AI narrator can facilitate open-ended player input without silently creating unsupported state changes.
- Define what a “game within a game” means for story content, game state, and playtesting.
- Define how a player or narrator builds and retains a discovered map without exposing undiscovered parts of the authored graph.
- Consider puzzle progress, hints, failed attempts, branching outcomes, and replay/audit behavior.
- Clarify which transformations and narrator interactions are narrative-only and which would require new engine state.
- Establish authoring and validation guidance so AI tools do not invent unsupported mechanics.

## Non-goals

- Selecting or implementing a puzzle-answer evaluation mechanism in this RFC.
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

## Questions to resolve

1. What kinds of puzzle answers should the game support: structured choices, exact accepted answers, authored state transitions, or another bounded form?
2. If an AI narrator interprets a free-text answer, what engine-checked evidence or action is required before state changes?
3. Which additional state effects, if any, are needed for meaningful puzzles and in-world games?
4. How should the system handle wrong answers, retries, hints, ambiguity, and attempts to bypass a puzzle through narration?
5. Does “game within a game” mean only a narrative framing, or should a story be able to run a distinct nested game state?
6. Who owns the discovered map: the player, the external AI narrator, the game engine, or a combination?
7. Should discovered locations persist in game state, be reconstructed from action history, or remain notes maintained by the player or narrator?
8. How can the narrator use observed exits to draw or explain a map without revealing unobserved places or hidden connections?
9. Should character appearance or identity changes be supported as explicit state, or remain narrative descriptions?
10. How should authors and AI agents declare that a puzzle is narrative-only versus mechanically enforced?
11. What user-facing test tools would let an author verify both the intended story beat and the authoritative engine outcome?

## Decisions from the story-authoring exercise

- Picking up an item is an explicit action on a visible object. A successful pickup adds the item to inventory once; the object remains visible, but is no longer offered as available to pick up.
- A story may attach item grants to a declared event. Each event's grants are applied at most once per game, even if its trigger is reached again. The fired-event state is saved with the game.
- Event grants are limited to adding declared item IDs; this does not introduce scripts or arbitrary state mutation. They can be triggered by supported story events such as entering a location, picking up an item, or successfully using an item. A cutscene without one of these existing triggers remains narrative-only.
- Initial item discovery and event rewards are both engine-authoritative. Narration alone cannot add an item.

## Initial direction from the story-authoring exercise

The first example story will use a complex, interconnected authored location graph and rely on gradual discovery: the player or external AI narrator may keep a map of places and exits already encountered, while undiscovered areas remain unknown. The current engine does not guarantee map persistence or generate a discovered map. The story will use explicit item pickup and one-time event grants, and supported item/object interactions rather than typed-answer puzzle evaluation. Its in-world machine may represent the player's AI narrator in the fiction, and the ending may describe a mind-merging transformation, but neither will claim to identify or change the external AI tool. These choices constrain the example story; they do not settle whether future versions should add map state or new puzzle rules.

## Related records

- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0002: Determinism, Rules Engine, and Anti-Cheat](0002-determinism-rules-engine-and-anti-cheat.md)
- [RFC 0003: Narration Layer and LLM-Agnostic Player Interface](0003-narration-layer-and-llm-agnostic-player-interface.md)
- [RFC 0007: Storyline Content Packs and Discovery](0007-storyline-content-packs-and-discovery.md)
- [RFC 0013: Story Authoring Workflow and Tools](0013-story-authoring-workflow-and-tools.md)
