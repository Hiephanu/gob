# File Naming & Spec Template for AI Coding Agents

## 1. Directory structure

```
docs
├── specs/
│     ├── active/           # in progress
│     │   └── 2026-08-18-checkout-flow.md
│     ├── done/             # merged, kept as reference
│     │   └── 2026-07-02-user-auth.md
│     └── template.md
└── AGENTS.md         # (or CLAUDE.md) — persistent context for the whole repo
```

## 2. File naming convention

```
YYYY-MM-DD-<short-feature-name>.md
```

Examples:
- `2026-08-18-checkout-flow.md`
- `2026-08-18-fix-login-timeout.md`
- `2026-08-18-refactor-payment-service.md`

Rules:
- Date prefix makes it easy to sort by time and see which specs are old/new.
- Feature name in kebab-case, max ~5 words, no unclear abbreviations.
- 1 file = 1 feature/bug — don't bundle multiple things into one spec.

## 3. Spec content template

```markdown
# <Feature name>

## Goal
1-2 sentences: what problem this solves, and for whom.

## Context / Constraints
- Related files/modules: `src/checkout/*`
- Do not touch: `legacy/payment-v1/`
- Conventions to follow: use repository pattern, don't call Eloquent directly in controllers

## Detailed requirements
- [ ] Requirement 1: ...
- [ ] Requirement 2: ...
- [ ] Edge case: if user is not logged in, ...

## Definition of Done
- Test `test_checkout_flow.py` passes
- Build succeeds: `npm run build`
- No leftover TODOs/console.log

## Implementation plan (agent fills this in after Explore/Plan)
1. Read file X, Y to understand the current flow
2. Modify function A in file B
3. Write a test for case C
4. Run `npm test` to verify

## Progress log
Update this after finishing each step above — keep entries short (1-2 lines). This is what lets you (or the agent, in a fresh session) pick the task back up without re-explaining everything.

- [x] 1. Read file X, Y — done 2026-08-18. Found existing pattern in Y, reused it.
- [x] 2. Modified function A in file B — done 2026-08-18. Deviated from plan: also had to update caller in file C, not listed originally.
- [ ] 3. Write test for case C — in progress. Blocked: unclear what "logged out" should return, need to confirm with product.
- [ ] 4. Run `npm test`

## Status
- [ ] Planning
- [ ] Coding
- [ ] Reviewed
- [ ] Merged — move to `specs/done/`
```

## 4. Tips

- After merging, don't delete the file — move it to `specs/done/` to serve as future reference (spec-anchored, not spec-first-then-discard).
- If the agent fails twice in a row on the same spec, update the "Context/Constraints" section before retrying, instead of repeating the exact same prompt.
- You can let the agent create this spec file itself (tell it to "write the plan to `specs/active/...md` before coding") instead of writing it by hand every time.
- For a task spanning multiple sessions or days: after each session, tell the agent to update the Progress log before you `/clear`. Next session, just say "read `specs/active/xxx.md` and continue" — no need to re-explain what's done.
- If the Progress log grows past ~20-30 entries (multi-week task), split reasoning/decisions into a separate `xxx-decisions.md` and keep this file to just the checklist — a long log is harder for the agent to read in one pass than a short one linking out to detail.
- For genuinely large tasks, don't rely on one long chat session. Break the plan into independent steps, clear context between them, and let the spec file — not the conversation history — be the source of truth for what's done.