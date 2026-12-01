---
name: testing
description: Assess a project's test infrastructure and recommend task-specific tests, seams, and setup before implementation. Use only when the user requests this assessment or approves it as a helper.
---

# Testing assessment

1. Inspect the existing test commands, frameworks, conventions, and relevant tests. Read the environment rather than restating what its configuration already makes obvious.
2. For the proposed change, identify the behavior that needs a test, a useful seam, the smallest relevant test layers, and how to verify the result.
3. Put the task-specific test approach and any required setup into the implementation plan.
4. If the project lacks necessary test infrastructure, propose the smallest setup and wait for approval before changing files or installing dependencies.
5. During implementation, use red-green TDD in small slices. Do not write an entire test suite before implementing behavior.
6. Maintain a useful root `TESTING.md` when the approved work changes project testing guidance or setup.

This skill assesses and plans testing. It does not waive the project's plan approval, read-only review, or Git rules.
