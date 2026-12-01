---
name: chore
description: Plan and carry out behavior-preserving maintenance in an app or developer tool. Use only when the user directly invokes this skill or approves it from /workflow.
---

# Chore workflow

Follow the concrete change workflow and approval rules in the root `AGENTS.md`.

1. Confirm that the requested work is intended to preserve behavior. If behavior should change, reclassify as a feature or bug.
2. Inspect the relevant code, tests, project conventions, and any affected dependency or tooling configuration. Use the project's grilling process to clarify boundaries and how behavior preservation will be verified.
3. Present a proportionate plan with behavior-preservation checks and wait for explicit approval. Ask before creating missing planning files.
4. Implement sequentially with TDD where behavior or interfaces are affected. Avoid unrelated cleanup.
5. Run relevant checks and the read-only review and handoff required by `AGENTS.md`.
