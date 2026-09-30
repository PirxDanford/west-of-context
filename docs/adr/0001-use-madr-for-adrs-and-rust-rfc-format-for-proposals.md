# Use MADR for Decisions and the Rust RFC Format for Proposals
Status: Accepted
Date: 2026-09-29


## Context and Problem Statement

West of Context needs a durable, reviewable way to record both settled architectural decisions and proposals. 

## Decision Drivers

* Keep records readable as plain Markdown without requiring a generator or CLI.
* Distinguish decisions that have been made from proposals that remain open to review.
* Preserve enough rationale, alternatives, implementation detail, and status to guide future work.
* Keep links stable and correct from the records' `docs/` locations.
* Reuse established, publicly documented formats rather than inventing project-specific templates.

## Considered Options

* Use MADR for ADRs and the Rust RFC template for RFCs.
* Use a single lightweight template for both decisions and proposals.
* Adopt a tool-specific ADR/RFC generator and its directory conventions.

## Decision Outcome

Chosen option: use [MADR](https://adr.github.io/madr/) for Architectural Decision Records and the section structure of the [Rust RFC template](https://github.com/rust-lang/rfcs/blob/master/0000-template.md) for project RFCs. Keep both collections in `docs/adr/` and `docs/rfc/`, respectively, using four-digit sequence numbers and lowercase kebab-case filenames. Records remain Markdown and do not require Rust, an ADR CLI, or generated metadata.

ADRs capture a single decision and its rationale. They use MADR's `Context and Problem Statement`, `Decision Drivers`, `Considered Options`, `Decision Outcome`, and `Consequences` sections. Include `Confirmation`, `Pros and Cons of the Options`, and `More Information` when they add useful evidence. Record status and date near the top.

RFCs describe a proposal and its review state. Use the Rust template's `Summary`, `Motivation`, `Guide-level explanation`, `Reference-level explanation`, `Drawbacks`, `Rationale and alternatives`, `Prior art`, `Unresolved questions`, and `Future possibilities` sections. Adapt Rust-specific metadata to SparkInsight: do not invent Rust issues or RFC pull requests. An RFC may be marked implemented, but the proposal and its implementation evidence remain distinguishable.

Use relative links between records in `docs/adr/` and `docs/rfc/`. Keep open questions and actionable follow-up tasks in the RFC or ADR they belong to, and link related records from within those documents. Each record should make its relevant decisions, questions, tasks, and dependencies understandable without a separate roadmap, central tracker, or other tracking directory. New decisions are recorded only after they are agreed; proposals and explorations are RFCs until resolved.

### Consequences

* Good, because decisions and proposals have different purposes and clear, consistent structures.
* Good, because the format is plain Markdown and requires no toolchain or generated files.
* Good, because the established sections make rationale, alternatives, consequences, and unresolved work discoverable.
* Bad, because migrating existing records requires documentation changes and link verification.
* Bad, because the Rust RFC template needs small metadata adaptations for a non-Rust project.

### Confirmation

New and revised ADRs should follow MADR's decision sections, and new and revised RFCs should use the Rust RFC section structure. Internal links must resolve from their `docs/` locations. A documentation check can verify the expected headings and scan for obsolete root-level directory references.

## Pros and Cons of the Options

### MADR for ADRs and Rust RFC structure for RFCs

* Good, because MADR is designed to record a decision and its alternatives in a concise form.
* Good, because the Rust RFC template provides a thorough structure for proposals, implementation detail, and open questions.
* Good, because both formats are Markdown-first and independently usable.
* Neutral, because the Rust RFC headings are used as a structure, not as a claim that SparkInsight is part of Rust.
* Bad, because the two document types require different templates and care when moving content.

### One shared lightweight template

* Good, because contributors would learn and maintain only one format.
* Bad, because a short decision record and a detailed, open proposal have different information needs; a shared template risks obscuring that distinction.

### Tool-specific ADR/RFC generator

* Good, because automation could generate numbered records and enforce a chosen template.
* Bad, because it adds a tool dependency and may impose directory or metadata conventions that do not match the repository.
* Bad, because the existing documentation does not need generated output to remain navigable.

## More Information

* [MADR full template and project guidance](https://adr.github.io/madr/)
* [Rust RFC template](https://github.com/rust-lang/rfcs/blob/master/0000-template.md)
