---
name: pr-review
description: Review an incoming pull request for readiness against its local planning criteria and supporting evidence. Use only when the user requests or approves a PR review; report only and never post, approve, or merge.
---

# Pull request review

This skill is a read-only readiness assessment, not a PR interaction.

1. Require the local planning ID and approved acceptance criteria. If either is missing, ask for it rather than inventing criteria.
2. Review the committed diff in two passes: **Standards** (project conventions, maintainability, and sound design) and **Spec** (each approved criterion and its evidence). The local review is complete without any plugin. If `/code-review` is available and the user approves, it may supplement these passes.
3. Assess evidence for each criterion, including relevant CI, tests, lint/static analysis, commit messages, and manual smoke-test results. Missing required evidence blocks readiness; do not treat absent evidence as a pass.
4. Report findings with severity and precise references, then give a readiness score and the evidence supporting it. A PR is ready only at 100%, with every criterion met and required evidence present.
5. Report only. Do not post comments, approve, request changes, merge, or modify files. After merge, suggest any local planning updates for user approval.
