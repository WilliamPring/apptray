# Dev Workflow Orchestrator Plugin Plan

**Note:** This plan has moved to the dedicated repo at `/home/will/repos/workflow-orchestrator/`.
This copy is retained for historical reference.

## Goal
Create a DSH plugin that orchestrates a configurable development workflow:
**Plan → Implement → Review → Fix → Verify**

Key design principle: Model selection is a configuration option, not a fixed requirement.
The plugin's value is in the workflow orchestration logic, not specific model choices.

## Core Workflow

### Phase 1: Plan (Root Agent - Turbo Fusion)
- Explore codebase thoroughly (read docs, architecture, conventions)
- Generate detailed implementation plan
- **Human approval gate** - user reviews/approves before proceeding

### Phase 2: Implement (Subagent - Qwen3-Coder)
- Receive plan and task description
- Implement features following project patterns
- Write/update tests
- Run test suite, fix failures
- Report changes made

### Phase 3: Review (Root Agent - Turbo Fusion)
- Review git diff of all changes
- Assess: correctness, patterns, edge cases, test coverage, bugs
- Report findings with severity levels

### Phase 4: Fix Cycles (Subagent - Qwen3-Coder)
- Iterative: Fix → Re-review → Assess improvement
- Stop when: findings < threshold OR max cycles reached OR no improvement
- Each cycle must show measurable improvement

### Phase 5: Verify (Root Agent)
- Run full test suite and build
- Report pass/fail, coverage, remaining issues

## Model Configuration Strategy

### Two-Layer Approach
1. **Plugin Settings (defaults)** - set once, persist across sessions
   - `default_plan_model`: model for planning/review (default: `deepseek/deepseek-reasoner`)
   - `default_implement_model`: model for implementation (default: `qwen/qwen3-coder`)
   
2. **Tool Parameters (per-call overrides)**
   - `plan_model`: override planning model for this task
   - `implement_model`: override implementation model for this task

### Default Behavior
- User calls workflow with just task → uses plugin setting defaults
- User specifies models → overrides for that call only

## Plugin Architecture

### Entry Point
```
src/index.js
  - registerTool("workflow-3model", ...)
  - read plugin settings for default models
```

### Tool Definition
```json
{
  "name": "workflow-3model",
  "parameters": {
    "task": "string (required)",
    "plan_model": "string (optional, overrides default)",
    "implement_model": "string (optional, overrides default)",
    "max_fix_cycles": "integer (optional, default 3)"
  }
}
```

### Approval Gates
Use DSH's user approval API for:
1. Plan review before implementation
2. Final results before marking complete

## Settings UI (Phase 2 - Future)
- DSH settings page for workflow plugin
- Model dropdown selectors
- Save defaults

## Implementation Steps

### Step 1: Fix Current Plugin Issues
- [ ] Make `plan_model` actually used (currently ignored)
- [ ] Add proper approval gate for plan review
- [ ] Add error handling and status reporting

### Step 2: Implement Plugin Settings
- [ ] Define plugin settings schema with defaults
- [ ] Read settings at plugin initialization
- [ ] Use settings as fallback for model parameters
- [ ] Add settings reload handling

### Step 3: Improve UX
- [ ] Better progress reporting during workflow
- [ ] Clear status messages at each phase
- [ ] Summary output with all phases

### Step 4: Testing
- [ ] Test with actual codebase changes
- [ ] Test model override parameters
- [ ] Test approval flow
- [ ] Test error recovery

## Success Criteria
- [ ] User can run workflow with just task description
- [ ] Models are configurable via plugin settings
- [ ] Models can be overridden per-call
- [ ] Plan requires human approval
- [ ] Fix cycles stop appropriately
- [ ] Clear progress and status throughout