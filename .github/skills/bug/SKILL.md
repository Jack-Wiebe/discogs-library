---
name: bug
description: Diagnose and fix a defect in an app or developer tool with a human-approved plan and regression test. Use only when the user directly invokes this skill or approves it from /workflow.
---

# Bug workflow

Follow the concrete change workflow and approval rules in the root `AGENTS.md`. Every defect is a bug.

1. Inspect the failing behavior and relevant code. Clarify expected behavior and observable acceptance criteria before theorizing.
2. For a straightforward defect, establish a reproducible failing case and plan a regression test and fix. For an intermittent, regressed, or resistant bug, recommend `/diagnosing-bugs`; ask before invoking it.
3. Present the plan and wait for explicit approval. Ask before creating missing planning files.
4. Implement the smallest scoped fix with a regression test, using red-green TDD. Run relevant checks and verify the original failure is fixed.
5. Complete the read-only review and handoff required by `AGENTS.md`.

Do not silently expand a bug fix into unrelated cleanup. If diagnosis reveals a broader issue, explain it and get approval for a new plan.
