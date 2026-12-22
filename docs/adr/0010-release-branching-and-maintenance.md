# Maintain Major Release Lines with Long-Lived Branches

Status: Accepted  
Date: 2026-12-22

## Context and Problem Statement

This greenfield project has no release history or established support expectations. Serious v2 work is expected to start only after v1 is complete; until v2 truly diverges, compatible fixes and minor improvements can continue on a shared line. We need a simple way to prepare releases and maintain older versions if user needs warrant it.

## Decision Drivers

* Keep `main` aligned with the latest stable release.
* Support older major versions without bringing in newer features.
* Delay the overhead of parallel release lines until they are needed.

## Considered Options

* Use `main` and release tags only.
* Create short-lived branches for each release.
* Maintain a `release/vN` branch for each major version that diverges or remains supported.

## Decision Outcome

Use `release/vN` for major-release preparation and, when needed, maintenance. `main` represents the latest stable release and can stay aligned with the current release branch while work remains compatible. Start serious v2 work only when v1 is complete and v2 is genuinely separate; create `release/v2` from `main` at that point.

Tag prereleases and stable releases from the corresponding branch using SemVer (for example, `v1.0.0-rc.1` and `v1.0.0`; see [ADR 0009](0009-use-semantic-versioning-for-compatibility.md)). Merge a major release into `main` when it ships, and retain its branch for vN.x fixes as needed. While branches are aligned, merge compatible changes between them. Once they diverge, forward-port fixes only to lines they affect; a branch's existence alone does not promise support.

This is an initial policy, not a permanent commitment. Revisit it as release experience, maintenance effort, and user needs become clearer.

### Confirmation

`main` tracks the latest stable release; `release/vN` supports that major's releases when needed. Prereleases and releases are tagged from their major line, which is merged to `main` when the major ships.

## Consequences

* Good, because compatible work can share a line until a major version genuinely diverges.
* Good, because older supported versions can receive fixes independently.
* Bad, because diverged lines require deliberate forward-porting and additional testing.

## Pros and Cons of the Options

### `main` with release tags only

* Good, because there is one branch to integrate.
* Bad, because maintaining an older major later requires recreating its branch from a tag.

### Short-lived release branches

* Good, because release preparation is isolated.
* Bad, because repeated branch creation adds overhead for ongoing major-version maintenance.

### Major-version branches

* Good, because each divergent, supported major has a clear place for releases and fixes.
* Bad, because multiple active lines increase maintenance effort.

## More Information

* [ADR 0009: Use Semantic Versioning for Compatibility](0009-use-semantic-versioning-for-compatibility.md)
