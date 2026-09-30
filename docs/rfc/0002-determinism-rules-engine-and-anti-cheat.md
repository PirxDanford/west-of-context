# RFC 0002: Determinism, Rules Engine, and Anti-Cheat

Status: Implemented  
Author: Project contributors  
Date: 2026-09-29

Implementation evidence: the Go engine implements the versioned per-game PCG check resolver, structured public check results, private random audit records, rejection rollback, and commit-aware persistence errors in [random.go](../../internal/game/random.go) and [engine.go](../../internal/game/engine.go). The Brassbound pressure-balancing wheel is the first production caller: using the ratchet key makes a public `1d20 >= 8` check; failure is recorded as a retryable resolved action with no item or quest effects, while success balances pressure and applies the authored journal/quest effects. This is one authored check, not a general combat system. Package format and embedded-story schema 1.0.0 include typed checks, presentation profiles, and authored scene spatial relations and viewpoints; these features do not change check resolution and are covered by [library_test.go](../../internal/storylib/library_test.go). Save format 1.0.0 persists resolved random events, correction-bearing action history, and accepted presentation artifacts, and initializes a fresh stream on restore in [save.go](../../internal/game/save.go). Focused golden-vector, check, disclosure, save, and error-path coverage is in [engine_test.go](../../internal/game/engine_test.go), with MCP error serialization and committed-action recording in [server.go](../../internal/mcpserver/server.go) and MCP check-result coverage in [server_test.go](../../internal/mcpserver/server_test.go).

## Summary

Specify how the engine resolves game rules, randomness, combat, and other consequential outcomes so that narration can be creative without changing what happened.

## Motivation

Players need outcomes that are consistent, auditable, and replayable. Dice rolls, combat, checks, and quest transitions cannot depend on an LLM's prose or hidden reasoning; at the same time, the design must decide what reproducibility means when a game intentionally includes randomness.

## Guide-level explanation

The client-side LLM interprets the player's prose and submits a structured game command. The engine does not parse that prose; it checks whether the command is legal, evaluates the relevant rules and engine-controlled randomness, commits the resulting state transition, and returns both the outcome and enough structured facts for narration. The LLM may describe the outcome but cannot revise it. Given the same authoritative starting state, canonical command sequence, immutable storyline, game/rules version, and random draws, the engine must produce equivalent authoritative state and structured outcomes. Narration, rendering, and serialized byte layout are not part of that guarantee.

## Reference-level explanation

### Scope

- Define the rules-resolution pipeline and which state transitions require server validation.
- Specify random-event representation, roll results, modifiers, and audit data.
- Address combat, checks, failures, retries, and action ordering.
- Define threat models and what anti-cheat guarantees are meaningful for a single-player MCP game.
- Establish testability and reproducibility requirements, including their relationship to snapshots and replay.

### Authority and rules resolution

The local game engine is authoritative for every consequential outcome. Clients may submit only the structured command and arguments defined by the game contract. They cannot supply or override a roll, modifier, target number, success result, state change, or action order. The engine validates the command and derives applicable rules and modifiers exclusively from the current authoritative state and the immutable storyline/rules data associated with that game.

Resolve each command as one per-game operation:

1. Validate its shape and canonicalize arguments. Malformed requests are request errors, not game actions.
2. Check legality against the current state. A rejected in-game command changes neither game state nor random-generator state; it is recorded as a rejected action as specified by RFC 0001.
3. Resolve a legal command against a single authoritative state revision. Any random draws and all derived changes belong to this resolution.
4. Commit state changes, random-generator advancement, the resulting structured outcome, and its action-history entry as one logical in-memory transition. A legal action that fails a check is still a resolved action; failure is its outcome, not a command rejection. Automatic snapshot persistence may follow this commit. If persistence fails, the engine must report the error and must not roll back or persist only part of the state/RNG/history transition.
5. Return the committed state revision and structured facts where the transport permits. If a persistence error leaves the caller unsure whether the action committed, the caller must treat the result as uncertain and read current context/action history before retrying. The client may narrate confirmed facts but cannot reinterpret them as a different outcome.

Rules that affect state or outcomes must be explicit, testable, and versioned with game behavior and storyline content. Storyline data may configure rules but must not execute arbitrary code. A rule definition must specify its random distribution, applicable modifiers, arithmetic, comparison operator, and any tie, critical, or reroll behavior. This RFC does not select a universal combat system, dice expression, attribute list, or difficulty scale.

### Determinism and random state

Determinism means equivalent authoritative state and structured rule outcomes for the same initial authoritative state, canonical commands, immutable storyline, game/rules version, and random draws. It does not mean identical narration, generated media, timestamps, JSON formatting, or diagnostics.

Each active game instance owns an independent pseudorandom stream. Initialize its seed from the operating system's cryptographically secure random source when a game starts or a save is restored; do not derive it from the game ID, wall-clock time, client input, or another game's stream. Do not accept a player-selected seed through ordinary game commands. Tests may inject a fixed seed through a test-only seam. The generator is PCG-XSH-RR 64/32 with a fixed stream increment, identified as `pcg-xsh-rr-64-32-v1`; bounded die draws use rejection sampling before mapping to the inclusive range 1 through the number of sides, avoiding modulo bias. The algorithm and mapping are part of the game behavior version; do not rely on a process-global generator or an implementation whose output sequence is unspecified across runtime versions.

Do not persist the generator seed or internal state. Persist each resolved random draw and its resulting rule outcome in that action's engine-owned audit record. Those committed outcomes are immutable: loading or replaying a save must never rerun a previously resolved check. Restoring a save starts a fresh stream for future actions; reproducing the same future random sequence after restoration is not a guarantee. Normal player-facing MCP context and results must not expose the seed or raw generator state. A portable save is player-controlled data, not a secrecy boundary; save-format representation and conversion are governed by RFC 0006.

Randomness is consumed only when a legal rule explicitly calls for a draw. Rejected commands, read-only commands, validation, narration, and rendering must not consume draws. If snapshot persistence fails after an in-memory commit, the state, resolved random outcomes, and action record remain committed together; the failure must be surfaced so a caller does not blindly repeat the action. A permitted reroll, advantage/disadvantage rule, or other multi-draw mechanic must have a finite, rule-defined draw count and selection rule; it cannot be improvised by the client or narrator.

Every random resolution must be represented in structured engine-owned audit data associated with its action. Record enough information to explain and verify the resolution: stable check/rule identifier, draw order and individual die/value results, modifier values and rule-defined sources, arithmetic/selection applied, target or comparison rule where applicable, final result, and disclosure policy. The precise wire-field names are an implementation detail. Player-facing results expose only facts allowed by the rule's disclosure policy; a hidden roll must not leak through ordinary action history, context, or narration inputs. Full audit data is retained with the save/replay data required by RFC 0006. Hiding a result from an MCP response does not make it secret from the owner of the local machine.

Consequential arithmetic must have defined integer/overflow behavior or another explicitly specified cross-platform representation. Rule results must not depend on map iteration order, goroutine scheduling, local time, floating-point behavior that can differ across targets, or unrecorded external-service responses. If a future rule intentionally depends on external input, that input and its provenance must be captured as part of the action before it can be replayed.

### Action ordering, retries, and rerolls

State-changing commands for one game are resolved serially. A concurrent command rejected with `game_busy` is not run, does not consume random state, and is not added to action history, consistent with RFC 0001. Commands for separate game IDs have independent state and random streams.

The engine does not infer that two sequential, identical commands are duplicates: each is a new player action and may consume new random draws. RFC 0001 does not promise delivery-level deduplication. If a client is unsure whether a state-changing call committed, it must inspect the game's context/history before retrying; blindly repeating a random or otherwise state-changing command may apply it again. A game rule's explicit reroll is different from a repeated tool call and follows the finite rule-defined procedure above.

### Replay, snapshots, and testing

Snapshots are authoritative load points for game state and committed history. Restoring one preserves all resolved random results but starts a fresh stream for future resolutions; identical future draws after restore are not promised. A replay or verification run is guaranteed to reproduce equivalent authoritative states and structured outcomes only when it has the same canonical commands, starting state, immutable storyline, game/rules version, and recorded random draws. Action records must retain random outcomes needed to verify or replay without depending on a future generator implementation. A replay under changed rules or content is a migration or a new simulation, not an exact replay; it must not silently replace the recorded historical outcome. RFC 0006 owns the save/replay format and compatibility policy.

Tests for rules must use injected deterministic random sources, assert both outcomes and resulting state, and cover boundary values, modifiers, ties, allowed rerolls, rejected actions not consuming draws, and save/restore continuation. Golden vectors for each supported generator version detect accidental changes to its sequence or bounded-draw mapping. Property tests may supplement these cases but do not replace fixed examples for consequential rules.

### Threat model and anti-cheat guarantees

For the current local, single-player game, anti-cheat means maintaining a single in-process authority boundary: the client/narrator cannot choose outcomes, forge a successful result through a command, or mutate engine state except through validated commands. It does not mean protecting a game from the person who controls the local executable, process, filesystem, or save files. A local hash/checksum detects accidental corruption only; it is not proof against deliberate editing when the player can recompute it. Hidden rolls are presentation policy, not a security guarantee against that owner.

No competitive fairness, tamper-proof audit, trusted seed secrecy, or remote-player authorization is promised. A hosted or multiplayer deployment requires a separately specified trusted authority, identity/access control, and an adversarial threat model before it can claim those guarantees; it is outside this RFC's current scope.

### Non-goals

- Selecting every game mechanic or balancing a particular campaign.
- Preventing a player who controls their own local server from modifying it.
- Requiring identical narrative text during replay.

## Drawbacks

Server-side rules add implementation and content-authoring work. Strong reproducibility can also constrain rules that depend on real time, external services, or intentionally hidden information.

## Rationale and alternatives

Engine-side outcomes preserve a single source of truth and permit verification. A persisted per-game stream gives varied play while making state restoration and controlled tests reproducible. Recording resolved random facts also avoids making historical outcomes depend on a later RNG implementation. Letting the LLM decide outcomes is simpler initially but produces inconsistent results and makes save/replay unreliable. A fully deterministic ruleset is possible, but this RFC permits controlled randomness without claiming that randomness itself is cryptographically fair or tamper-proof.

Alternatives rejected:

- Let the client or narrator provide rolls, modifiers, or outcomes: rejected because clients are not authoritative and can vary or be prompted to fabricate results.
- Use an unseeded process-global random source: rejected because games interfere with one another and runs cannot be reproduced or restored reliably.
- Reseed each roll from time, game ID, or command text: rejected because these are not stable, independent entropy sources and make draw behavior hard to audit.
- Treat the action log as sufficient proof or make the local save hash a security feature: rejected because a command transcript may omit rule inputs/random results and a local owner can edit both data and an unkeyed digest.
- Promise deterministic replay across changed rules, content, or engine behavior: rejected because the same command can legitimately resolve differently after a rules change.

## Prior art

* [Deterministic Lockstep](https://gafferongames.com/post/deterministic_lockstep/) defines determinism as identical results from identical initial conditions and inputs, and documents how hidden random draws, operation order, floating-point behavior, and platform differences can break that guarantee. Its networking and frame-synchronization machinery is unnecessary for this turn-based local game; the applicable lesson is to control and record all outcome-affecting inputs and to state the limits of reproducibility.
* [Event Sourcing](https://martinfowler.com/eaaDev/EventSourcing.html) distinguishes a current-state snapshot from an event log and describes replay/reconstruction and the complications caused by external queries and code changes. RFC 0006 uses the same distinction: a history is not automatically an authoritative replay log, and rule/content versions and random outcomes must be retained when replay is promised.
* [Godot RandomNumberGenerator](https://docs.godotengine.org/en/stable/classes/class_randomnumbergenerator.html) documents saving/restoring generator state and reproducing a sequence from a seed, while explicitly warning that its underlying algorithm is an implementation detail. This RFC pins its active-stream algorithm but, unlike a state-restoring design, saves each committed result rather than generator state; future draws after restore begin from a fresh stream.
* The [Go `math/rand/v2` documentation](https://pkg.go.dev/math/rand/v2) distinguishes simulation-oriented pseudorandomness from security-sensitive randomness, and the [Go `crypto/rand` documentation](https://pkg.go.dev/crypto/rand) provides the operating-system-backed secure source used to initialize an active game's seed. This RFC uses secure entropy for initial unpredictability and a separately controlled, reproducible generator for game outcomes; neither role is substituted for the other.

These references support the boundaries above, not a commitment to a particular tabletop ruleset or to a multiplayer lockstep architecture. Reviewed 2026-09-30.

## Unresolved questions

No rule-resolution or threat-model questions remain within this RFC's local single-player scope. RFC 0006 specifies the saved random audit and format compatibility; RFC 0001 specifies that persistence errors identify a committed action and direct clients to inspect history/context before retrying. A future hosted or competitive mode requires a new threat-model decision; it is not an implicit extension of these local guarantees.

## Future possibilities

An explicit rules and event model could support deterministic tests, campaign auditing, spectator views, and replay under pinned rules versions.

## Related records

- [ADR 0002: Accept Structured Commands and Keep Game State Authoritative](../adr/0002-structured-command-input-and-authoritative-game-state.md)
- [RFC 0001: MCP Game Engine Core](0001-mcp-game-engine-core.md)
- [RFC 0006: Save, Load, and Replay](0006-save-load-and-replay.md)