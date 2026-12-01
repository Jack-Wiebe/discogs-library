# Agent workflow

This project uses a human-approved workflow for designing, building, and assessing apps and developer tools. Treat [`AGENT_SKILLS.md`](AGENT_SKILLS.md) as the index for the project-local skills and optional helpers.

## Route the request

Use `/workflow` as the default entrypoint for project work.

- If the user has a concrete change in mind, classify it as a `feature`, `bug`, or `chore`, then recommend the matching skill: `/feature`, `/bug`, or `/chore`. Ask before invoking a recommended skill. If the user declines, continue the same process in the current conversation. A direct skill invocation is consent.
- Every defect is a bug. A chore preserves behavior. A feature changes or adds behavior. Treat prototypes as early feature work, not as a separate path.
- If the user is asking what the project should become or wants an open-ended assessment, route to `/discovery`. Discovery is read-only and does not create implementation plans or backlog entries.
- For a requested worktree review, recommend `/pre-commit-review`; for an incoming PR readiness review, recommend `/pr-review`. Ask before invoking either unless directly requested.
- Users can invoke any project skill directly. A request to skip the workflow is permission to proceed without its gates for that task; still clarify material uncertainty and preserve the user's safety and Git boundaries.

## Concrete change workflow

1. **Understand and grill.** Inspect the relevant project context and existing domain language, then use the local interview method below. Challenge ambiguous terms and use concrete scenarios. Do not write glossary or ADR changes before plan approval.
2. **Plan.** Always produce a plan before implementation, sized to the task. Include acceptance criteria, test approach, likely files/seams, and relevant risks. Use native CLI Plan mode when useful, but it does not replace the explicit approval gate. Ask for approval before implementation or plan-dependent documentation changes.
3. **Track.** After approval, move the task into `planning/in-progress.md`; the first entry records the approved plan. Keep `planning/backlog.md`, `planning/in-progress.md`, and `planning/completed.md` as the local tracker. Create missing planning files only after asking for approval. Track all work, but keep one active parent task; represent child slices and multi-session specs inline rather than creating many ticket files. Queue new tasks while one is active. Switch tasks only when the user explicitly asks to park the current one, preserving its progress summary.
4. **Build.** Work sequentially by default. Use TDD in small red-green slices. Parallel implementation is allowed only in worktrees or branches the user prepared. For a multi-session task, adapt spec, tracer-ticket, blocking-edge, and Wayfinder concepts to the local Markdown tracker; do not assume an issue tracker or create separate issue files. Update a useful root `TESTING.md` when the approved work changes testing guidance or setup.
5. **Review and hand off.** Run the required checks and review all worktree changes against `HEAD`, including staged, unstaged, and untracked files. Reviewers report findings and do not edit. Confirmed secrets, unmet acceptance criteria, and failing required checks block handoff. Then provide test results, manual smoke-test criteria, and a suggested commit message. The user runs manual smoke tests and handles Git.
6. **Complete.** After the user confirms completion, summarize the task in `planning/completed.md` and clear it from the active entry. Do not move work to completed merely because implementation ended.

## Approval, files, and Git

- Keep the user in control of design and scope. A material scope change needs a new plan and approval.
- **Never run a Git mutation or a database migration.** Hard rule with no permission escape hatch: the user always performs both manually. A Git mutation is any command that writes to `.git/` or the working tree — `add`, `commit`, `restore`, `checkout`, `switch`, `reset`, `rebase`, `merge`, `stash`, `push`, `pull`, `fetch`, `tag`, `branch`, `clean`, `cherry-pick`, `revert`, `mv`, `rm`, `config`, `worktree`, `update-ref`, `apply`, or editing anything under `.git/`. If a command's effect on `.git/` is unclear, do not run it — ask. Read-only inspection is expected and encouraged: `status`, `log`, `diff`, `show`, `ls-files`, `check-ignore`, `cat-file`, `describe`, `ls-remote`, `remote -v`, and the list-only forms of `branch`, `tag`, and `worktree`. Hand over a suggested commit message instead of making the commit. Database migrations follow the same rule: this store is a JSON file today so none exist, but any introduced later are run by the user alone.
- Do not silently create planning, glossary, ADR, research, or other project files. Get approval when the workflow calls for a new file.
- When a request is a multi-session build, keep the approved spec and child slices within the local planning layout. Do not create hosted tickets.

## Interview method

Grill every concrete task before planning:

1. Map the unresolved decisions and their dependencies. Gather facts from the project, tools, and available sources instead of asking the user to look them up.
2. Ask all questions that can be answered now in one round. Keep dependent questions for a later round. Give a recommended answer for each question and phrase it so "yes" accepts the recommendation.
3. Wait for the user's answers, update the decision map, and ask the next round until the choices that affect scope and acceptance criteria are settled.
4. Summarize the shared understanding and get confirmation before presenting the implementation plan for approval.

Read the project glossary when present. Challenge conflicting or overloaded terms and ask concrete scenarios to test boundaries. After plan approval, update the glossary for resolved domain terms and offer an ADR only for a hard-to-reverse, surprising tradeoff with genuine alternatives.

## Skill prompts

For a relevant optional helper, recommend one skill, explain the benefit briefly, and ask whether to use it or proceed without it. Do not repeat a declined recommendation for the same task. Explicitly invoking a skill is consent. The normal workflow itself and the `/discovery` route are not optional add-ons once selected.

Use `/testing` to assess test infrastructure and propose the test seams and task-specific coverage for a plan. If test infrastructure is missing, propose setup and wait for approval. During implementation, use red-green TDD rather than writing a full test suite upfront.

Use `/pre-commit-review` for a read-only review of the complete worktree against `HEAD`. It reports only. Findings within the approved scope may be fixed and reviewed again; scope changes require a new plan.

Use `/pr-review` for incoming pull requests. It requires the local planning ID and criteria; ask for missing criteria rather than inventing them. A PR is ready only when it meets all criteria and has the required CI, test, static-analysis, and manual smoke-test evidence. Keep PR review manual until its rubric has been validated. Report only: do not post comments, approve, or merge.

Other optional routes include source-backed research when current external facts matter, Wayfinder-style decision mapping for huge or foggy efforts, architecture discovery for vague cleanup, and a retrospective after substantial or troubled work. Ask before invoking an optional helper, except that `/discovery` may research current external facts when materially useful; it must keep findings in the session and ask before creating a persistent artifact. Matt Pocock's plugin skills can supplement these local workflows, but no plugin is required.
