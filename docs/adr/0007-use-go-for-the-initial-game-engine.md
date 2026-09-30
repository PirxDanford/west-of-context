# Use Go for the Initial Game Engine

Status: Accepted  
Date: 2026-09-29

## Context and Problem Statement

The initial game application will contain the MCP server adapter and authoritative game engine. It needs to build and run easily on Windows first, Linux second, and possibly macOS later. The game is turn-based and text-first, while generated video belongs to an optional rendering integration. The implementation language should support a simple cross-platform executable without making the core depend on a real-time media pipeline.

## Decision Drivers

* Prioritize straightforward Windows and Linux builds.
* Keep distribution simple by producing native executables without requiring a separate runtime installation.
* Support a clear, testable boundary between MCP handling, command handlers, and game rules.
* Keep the core suitable for a turn-based adventure rather than optimizing for real-time graphics.
* Preserve the option to build for macOS later without making it an initial release requirement.

## Considered Options

* Use Go for the initial MCP server and authoritative game engine.
* Use Rust for the initial MCP server and authoritative game engine.
* Use a runtime-based language and package its runtime with the application.

## Decision Outcome

Chosen option: use Go for the initial game application, including the MCP adapter and authoritative game engine. Build and test Windows first and Linux second. Keep the code portable and avoid native C dependencies unless a concrete requirement justifies them. macOS remains a possible later build target, not a launch requirement.

This decision does not select a video-generation or playback implementation. The game engine emits structured scene information; optional rendering integrations own media generation, encoding, and playback. Video smoothness is therefore not a reason to use Rust for the authoritative game engine.

### Confirmation

The project should maintain repeatable builds and tests for supported targets. Platform-specific behavior and dependencies should remain isolated, and adding macOS should not require changes to game rules or command semantics.

## Consequences

* Good, because Go supports a straightforward native build workflow for Windows and Linux.
* Good, because one language can implement the MCP adapter, command handlers, and game rules in the initial application.
* Good, because the language choice does not constrain optional rendering integrations to use Go.
* Good, because macOS can be considered later without complicating the initial target list.
* Bad, because Go's type system and runtime model differ from Rust's stronger compile-time guarantees.
* Bad, because each target still needs platform-aware build and test validation; cross-compiling alone does not prove the app works on that platform.

## Pros and Cons of the Options

### Go

* Good, because it has a direct native executable build workflow for common desktop and server targets.
* Good, because it is practical for a small server and turn-based domain logic.
* Good, because the same command handlers can be tested without starting MCP transport.
* Bad, because some errors that Rust can prevent at compile time must be handled through Go design, testing, and review.

### Rust

* Good, because its type system can express strong invariants and ownership constraints.
* Good, because it offers low-level control if future engine workloads need it.
* Bad, because its development and cross-platform toolchain setup may add complexity without a current real-time or performance requirement.

### Runtime-based language

* Good, because rapid iteration and available MCP client/server libraries may be attractive.
* Bad, because distributing a self-contained app can require additional packaging or a bundled runtime.

## More Information

* [ADR 0005: Start as One App with Isolated Command Handlers](0005-start-as-one-app-with-isolated-command-handlers.md)
* [ADR 0006: Use TDD and SOLID as Engineering Practices](0006-use-tdd-and-solid-as-engineering-practices.md)
* [RFC 0001: MCP Game Engine Core](../rfc/0001-mcp-game-engine-core.md)
* [RFC 0005: Scene Descriptor Schema and Rendering Pipeline](../rfc/0005-scene-descriptor-schema-and-rendering-pipeline.md)
* [RFC 0012: Desktop Platform Support and Release Validation](../rfc/0012-desktop-platform-support-and-release-validation.md)