# Workflow Plugin - Gap Analysis & Improvements

## Critical Gaps

### 1. Error Handling & Recovery
- **What if implementation fails?** Need retry logic with different approaches
- **What if tests can't pass?** Should report stuck state, not loop forever
- **API timeouts/failures?** Need retry with backoff
- **Mid-workflow errors?** Should save state and report where it failed

### 2. Fix Cycle Logic is Fragile
- "Findings < threshold" assumes findings are countable/comparable
- **Severity matters more than count**: 1 critical bug > 10 minor style issues
- Should track: critical, major, minor findings separately
- User should be able to define what "done" means

### 3. No Scope Control
- **Large codebases:** Exploration phase could take 30+ minutes
- **Small tasks:** Full workflow might be overkill
- Should detect task complexity and adjust workflow depth

### 4. No Parallelism
- Multiple independent features could be implemented in parallel subagents
- Review could happen while remaining implementation continues

## Missing Features

### 5. Better Approval Flow
- Plan rejection → should trigger re-planning, not just stop
- Allow user feedback: "Good plan, but change X"
- Implementation checkpoint: show progress periodically
- Final approval: user reviews results before marking complete

### 6. No State Persistence
- Can't pause/resume workflow
- Session restart loses progress
- Should save checkpoint state for recovery

### 7. Limited Output/Reporting
- Where do results go? (file? DSH UI? console?)
- Should generate structured report with:
  - Changed files list
  - Test results
  - Known remaining issues
  - Links/references

### 8. No Cost/Time Awareness
- No token usage tracking across models
- No time estimates
- No cost estimation for user before starting

## Technical Issues

### 9. Plan Model Not Actually Used
- Current code defines `plan_model` parameter but never passes it to agent calls
- Planning uses root agent model regardless

### 10. Approval Gate is Fake
- Code says "In actual DSH plugin, this would use the approval API"
- Currently just assumes approval
- Need real `approve()` call that blocks until user responds

### 11. No Workspace Isolation
- What if workflow runs while user is editing?
- Should create worktree or branch for safety
- Risk of conflicts with user's ongoing work

## UX Improvements

### 12. Better Progress Feedback
- "Exploring codebase... (5 min)"
- "Implementing feature 2/5..."
- "Reviewing changes..."
- Real-time status updates during long operations

### 13. Interactive Mode vs Batch Mode
- **Batch:** Run entire workflow, report at end (current)
- **Interactive:** Check in at each major phase (better UX)

### 14. Configuration Complexity
- Too many parameters = decision paralysis
- Should have sensible defaults for most users
- Power users can customize

## Recommended Additions to Plan

### Priority 1 (Must Have)
- [ ] Real approval gate using DSH approval API
- [ ] Actually use `plan_model` parameter in agent calls
- [ ] Proper error handling with retry logic
- [ ] Severity-based fix cycle termination

### Priority 2 (Should Have)
- [ ] Create git branch for workflow changes
- [ ] Structured output report
- [ ] Better progress feedback
- [ ] Plugin settings for default models

### Priority 3 (Nice to Have)
- [ ] State persistence for pause/resume
- [ ] Cost/time tracking
- [ ] Parallel implementation of independent features
- [ ] Interactive vs batch mode options

## Questions to Answer

1. Should workflow create a git branch or work on current branch?
2. How should approval rejections be handled? (re-plan, abort, user input?)
3. What constitutes "done" for fix cycles? (no critical findings? user approval?)
4. Should there be a maximum runtime?
5. How much detail should progress updates include?