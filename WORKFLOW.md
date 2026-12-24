# 3-Model Development Workflow

Reusable multi-model development workflow for DeepSeek Harness projects.

## Architecture

| Stage | Model | Role | DSH Mechanism |
|-------|-------|------|---------------|
| 1 | Turbo Fusion | Lead: explore, plan, review | Root agent (this conversation) |
| 2 | Human | Approve plan/diff | Human-in-the-loop (built-in) |
| 3 | Qwen3-Coder | Implement & test | `subagent({model: "qwen3-coder", ...})` |
| 4 | Turbo Fusion | Review diff | Root agent inspects git diff |
| 5 | Qwen3-Coder | Fix findings | Another `subagent` call |

## Execution Pattern

### Phase 1: Plan (Turbo Fusion)
1. Explore codebase (read architecture docs, key files, conventions)
2. Create detailed implementation plan
3. Present plan to user for approval

### Phase 2: Implement (Qwen3-Coder)
For each feature/task:
1. Delegate to subagent with model "qwen3-coder"
2. Provide full context: plan, conventions, files to modify
3. Subagent implements code + tests + runs tests
4. Subagent reports back with results

### Phase 3: Review (Turbo Fusion)
1. Lead agent inspects git diff of changes
2. Verify correctness, patterns, edge cases
3. Run test suite independently
4. Identify any issues

### Phase 4: Fix (Qwen3-Coder)
If issues found:
1. Send findings back to subagent with model "qwen3-coder"
2. Subagent fixes issues
3. Run final tests
4. Report completion

## Key Principles

- **Single source of truth**: Lead agent maintains the plan and review criteria
- **Human approval gates**: User approves plan before implementation, can approve diff after
- **Independent review**: Lead agent reviews diff without relying on subagent's self-assessment
- **Iterative fixes**: Multiple subagent calls allowed for complex features
- **Test-driven**: Every feature includes tests, run after each implementation

## When to Use

- Multi-file features with architectural decisions
- Projects where code review quality matters
- Complex features where implementation risk is high
- When user wants human approval gates in the workflow

## DSH Configuration Required

```dsh
# Profile must have Qwen3-Coder available as subagent model
providers:
  - id: qwen
    models:
      - id: qwen3-coder
```
