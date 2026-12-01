---
name: feature
description: Plan and implement a new capability or a change to existing behavior through the project's human-approved feature workflow. Use only when the user directly invokes this skill or approves it from /workflow.
---

# Feature workflow

Follow the concrete change workflow and approval rules in the root `AGENTS.md`.

1. Inspect relevant code, tests, documentation, and domain language. Use the project's grilling process to clarify users, behavior, edge cases, and acceptance criteria.
2. Write a proportionate plan before editing. Include test seams and task-specific verification. Recommend `/testing` when test infrastructure or test design needs a focused assessment; ask before using an optional helper.
3. Wait for explicit approval of the plan. Then update the local tracker as described in `AGENTS.md`; ask before initializing missing planning files.
4. Implement sequentially with small red-green TDD slices. Keep changes within the approved scope.
5. Run required checks, complete the review and handoff described in `AGENTS.md`, and update completion tracking only after the user confirms completion.

Treat prototypes as early feature work. Do not create a separate prototype branch or bypass the feature plan and approval gates.
