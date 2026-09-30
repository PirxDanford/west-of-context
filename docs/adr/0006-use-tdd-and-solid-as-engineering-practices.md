# Use TDD and SOLID as Engineering Practices

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

The game engine will contain rules, state transitions, MCP command handling, and integrations that need to remain understandable as the prototype grows. Without shared engineering practices, behavior can become difficult to verify and protocol, domain, and presentation concerns can become tightly coupled. The project wants to use test-driven development (TDD) and SOLID principles while keeping the initial implementation practical.

## Decision Drivers

* Make game rules and command behavior verifiable through automated tests.
* Catch regressions as the state model and rules evolve.
* Keep domain behavior independent of MCP transport and optional integrations.
* Encourage small, understandable units without designing abstractions before they are useful.
* Keep the practices useful for a prototype rather than turning them into process overhead.

## Considered Options

* Use TDD as the normal development loop and apply SOLID as design guidance.
* Write implementation first and add tests when convenient.
* Require exhaustive test-first development and strict, mechanical application of every SOLID principle to every change.

## Decision Outcome

Chosen option: use TDD as the normal development loop for game behavior. Write or update a focused test that describes the expected behavior, observe it fail when practical, implement the smallest change that makes it pass, and refactor while keeping the tests passing. Tests should prioritize observable rules, command validation, and state transitions; unit, integration, and MCP contract tests should be used where each provides meaningful coverage.

Apply SOLID principles as design guidance, especially at boundaries between MCP adapters, command handlers, game rules, state, and optional integrations. Use the principles to reduce real coupling and clarify responsibilities, not as a requirement to create an interface, class, or abstraction for every concept. The test suite and design should remain proportionate to the risk and complexity of each change.

### Confirmation

Changes to game behavior should include focused automated tests. Command handlers and domain rules should be testable without requiring an MCP client or rendering service. Review should look for avoidable coupling and unnecessary abstractions, rather than count compliance with individual principles.

## Consequences

* Good, because tests provide executable examples of expected game behavior.
* Good, because test-first development can expose unclear rules before they are embedded in implementation.
* Good, because SOLID guidance supports the handler and connector boundaries recorded in [ADR 0005](0005-start-as-one-app-with-isolated-command-handlers.md).
* Good, because explicit permission to avoid mechanical application reduces overengineering risk.
* Bad, because writing and maintaining tests adds work, especially while rules and schemas are changing.
* Bad, because TDD does not guarantee good tests or a good architecture; review and design judgment remain necessary.

## Pros and Cons of the Options

### TDD with pragmatic SOLID guidance

* Good, because expected behavior is checked continuously as the engine evolves.
* Good, because boundaries can be tested without deploying separate applications.
* Good, because design principles guide decisions while leaving room for simple solutions.
* Bad, because the team must maintain a useful test suite and decide which level of test best fits each behavior.

### Implementation first, tests later

* Good, because an early prototype may appear faster to build.
* Bad, because tests can become biased toward existing implementation details and regressions may be found late.

### Strict TDD and mechanical SOLID compliance

* Good, because it creates a uniform process and may expose some design issues early.
* Bad, because rigid rules can slow exploration and encourage excessive interfaces or abstractions.
* Bad, because test-first sequencing is not equally valuable for every change, such as exploratory spikes or documentation.

## More Information

* [ADR 0005: Start as One App with Isolated Command Handlers](0005-start-as-one-app-with-isolated-command-handlers.md)
* [RFC 0001: MCP Game Engine Core](../rfc/0001-mcp-game-engine-core.md)