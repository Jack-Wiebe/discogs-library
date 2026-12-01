---
name: pre-commit-review
description: Perform a read-only review of all current worktree changes against HEAD before the user's commit. Use when the user requests a pre-commit or working-tree review, or approves this review as part of the workflow.
---

# Pre-commit review

Review the full worktree against `HEAD`, including staged, unstaged, and untracked files. Use `git diff HEAD` for tracked changes and `git status --short` to identify untracked files; read the untracked files as part of the review. Inspect relevant surrounding code, then compare the changes with the approved plan and acceptance criteria.

Report only; do not edit files or perform Git mutations. Prioritize actionable findings and include severity, file and line, why the change is problematic, and the criterion or behavior at risk. Distinguish confirmed blockers from recommendations.

Confirmed secrets, unmet acceptance criteria, and failing required checks block handoff. Do not report speculative concerns as confirmed facts. If there are no findings, state that and summarize the scope reviewed. Findings within the approved scope can be fixed and reviewed again; a scope change needs a new plan.
