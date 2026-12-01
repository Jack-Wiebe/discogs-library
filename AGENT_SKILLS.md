# Project skill routing

The project-local skills live under `skills/` in this starter pack and should be copied to the project's `.github/skills/` directory. They are self-contained; no Matt Pocock plugin is required. Use `/workflow` as the entrypoint for project work; users may also call a skill directly. See [`AGENTS.md`](AGENTS.md) for approval, planning, tracking, and Git rules.

| Skill | Use it for |
|---|---|
| `/workflow` | Route project requests to discovery or a concrete feature, bug, or chore path. |
| `/discovery` | Read-only project-health assessment or future-facing ideation. |
| `/feature` | Plan and build a behavior change or new capability. |
| `/bug` | Diagnose and fix any defect, with a regression test. |
| `/chore` | Make a behavior-preserving maintenance change. |
| `/testing` | Assess test infrastructure, propose test seams and task-specific tests, or plan setup. |
| `/pre-commit-review` | Read-only review of all worktree changes against `HEAD`. |
| `/pr-review` | Read-only incoming-PR readiness review against local criteria and evidence. |

These are project workflows, not a catalog of every installed plugin. For optional plugin skills, check `/skills list` and use the exact available name or plugin-qualified name. Ask before invoking an optional helper unless the user directly called it or approved its use. If the skill is unavailable or declined, proceed with the project workflow when possible.

Other optional helpers include:

| Skill | Suggest it when |
|---|---|
| `grill-with-docs` | You want the plugin's extended domain interview; the local interview method works without it, and glossary/ADR edits still wait for plan approval. |
| `domain-modeling` | Terminology, a glossary, or an architectural decision needs clarification. |
| `tdd` | The user wants explicit test-first implementation or integration tests. |
| `diagnosing-bugs` | A bug is intermittent, regressed, or resists a first-pass diagnosis. |
| `code-review` | A committed diff could benefit from a supplementary Standards/Spec review; the local `/pr-review` works without it. |
| `research` | Current external facts need source-backed investigation; it creates a Markdown artifact, so ask before using it. |
| `wayfinder` | The effort is too large or foggy to plan in one session; adapt its decisions to the local Markdown tracker. |
| `improve-codebase-architecture` | Vague cleanup may benefit from identifying deepening opportunities. |
| `retro` | A substantial build or troubled session merits a process retrospective. |
| `pr` | The user asks for a pull request body. |
| `prototype` | A throwaway implementation would answer a specific design question; treat it as early feature work. |
