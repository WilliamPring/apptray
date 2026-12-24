# 3-Model Development Workflow Plugin

DSH plugin that orchestrates a multi-model development workflow with human approval gates.

## Architecture

| Stage | Model | Role | DSH Mechanism |
|-------|-------|------|---------------|
| 1 | Turbo Fusion | Plan | Root agent explores & plans |
| 2 | Human | Approve | Approval gate (built-in) |
| 3 | Qwen3-Coder | Implement | `subagent({model: "qwen3-coder"})` |
| 4 | Turbo Fusion | Review | Root agent reviews diff |
| 5 | Qwen3-Coder | Fix | Another `subagent` call (iterative) |

## Installation

```bash
# Install as DSH plugin
dsh plugin install /path/to/plugins/workflow-3model
```

## Usage

```dsh
// Use the tool via plugin API
let result = tools["workflow-3model"].invoke({
  task: "Implement features X, Y, Z following the plan",
  repo: "/path/to/repo",
  plan_first: true,
  max_fix_cycles: 3
});
```

## Parameters

- `task` (required): Detailed task description
- `repo` (optional): Repository directory (defaults to session workspace)
- `plan_first` (optional, default: true): Generate plan before implementation
- `review_threshold` (optional, default: 10): Minimum findings before fix cycle
- `max_fix_cycles` (optional, default: 3): Maximum fix iterations

## Requirements

- Qwen3-Coder must be configured in DSH profile as available subagent model
- Git must be installed for diff review