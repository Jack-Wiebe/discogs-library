---
name: workflow
description: Route app and developer-tool work through the project's approved discovery, feature, bug, chore, testing, and review processes. Use when the user asks to change, improve, or evaluate a project without directly naming a workflow skill.
---

# Workflow router

Use the project rules in the root `AGENTS.md`. Classify the request before choosing a path.

1. If the user asks an open-ended question about what the project should become, how it is structured, or what should improve, route to `/discovery`.
2. If the user asks for an incoming PR readiness review, recommend `/pr-review`. For a review of current worktree changes, recommend `/pre-commit-review`. Ask before invoking unless the user directly requested that skill.
3. If the user has a concrete change in mind, classify it:
   - Behavior added or changed: `/feature`.
   - Defect or incorrect behavior: `/bug`.
   - Behavior-preserving maintenance: `/chore`.
4. If the distinction is unclear and changes the plan, ask a focused question rather than guessing.
5. For a concrete task, recommend the matching skill and ask whether to use it or proceed with the same workflow here. If the user accepts, invoke that skill. If they decline, continue the matching process in this conversation. Do not repeat a declined recommendation during the same task.
6. Once the path is clear, follow the approval, planning, tracker, implementation, review, and handoff rules in `AGENTS.md`. A direct invocation of `/workflow` does not waive those gates.

Treat `/discovery` as a separate read-only lane. Do not turn an exploratory assessment into an implementation plan or backlog entry unless the user selects an opportunity and starts the concrete workflow.
