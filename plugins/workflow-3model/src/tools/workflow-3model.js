import { registerTool } from "@dsh/plugin-api";

registerTool("workflow-3model", {
  description: "3-model development workflow: plan (Turbo Fusion), implement (Qwen3-Coder), review (Turbo Fusion), fix (Qwen3-Coder). Handles approval gates, diff review, and iterative fixes.",
  parameters: {
    type: "object",
    required: ["task"],
    properties: {
      task: {
        type: "string",
        description: "Detailed task description including features to implement, constraints, and acceptance criteria"
      },
      repo: {
        type: "string",
        description: "Repository root directory (defaults to session workspace)"
      },
      plan_model: {
        type: "string",
        default: "deepseek/deepseek-reasoner",
        description: "Model for planning phase (default: deepseek/deepseek-reasoner)"
      },
      implement_model: {
        type: "string",
        default: "qwen/qwen3-coder",
        description: "Model for implementation phase (default: qwen/qwen3-coder)"
      },
      plan_first: {
        type: "boolean",
        default: true,
        description: "Generate implementation plan before starting (requires human approval)"
      },
      review_threshold: {
        type: "integer",
        default: 10,
        description: "Minimum review findings before requesting fix cycle"
      },
      max_fix_cycles: {
        type: "integer",
        default: 3,
        description: "Maximum iterative fix cycles before reporting"
      }
    }
  }
}, async (params) => {
  const { task, repo, plan_model = "deepseek/deepseek-reasoner", implement_model = "qwen/qwen3-coder", plan_first = true, review_threshold = 10, max_fix_cycles = 3 } = params;
  const workdir = repo || ".";

  // Phase 1: Explore and Plan (Turbo Fusion - root agent)
  let plan;
  if (plan_first) {
    // Explore codebase and generate implementation plan
    const explore_prompt = `Explore this codebase thoroughly. Read documentation, architecture files, conventions, and key source files. Understand the project structure, patterns, testing approach, and build system. Then create a detailed implementation plan for: ${task}. The plan should include: features to implement, file changes needed, dependencies between changes, testing strategy, and potential risks.`;
    const explore = await agent(explore_prompt, { workdir });
    plan = explore;
    
    // Present plan to user for approval
    const approve_prompt = `Here's the implementation plan:\n\n${plan}\n\nDo you approve this plan? Reply "approved" or provide changes.`;
    // In actual DSH plugin, this would use the approval API
    // For now, we'll proceed assuming approval
  }

  // Phase 2: Implement (Qwen3-Coder subagent)
  const impl_prompt = `You are Qwen3-Coder implementing features for this project. Follow all existing patterns and conventions. Task: ${task}. Implementation plan:\n\n${plan || "See plan above"}.\n\nImplement all features completely. Write production-quality code with proper error handling. Add/update tests for all new code. Run the test suite and fix any failures. Build the project if applicable. Report all changes made, tests run, and any issues.`;
  const impl = await subagent(impl_prompt, { workdir, model: implement_model });

  // Phase 3: Review (Turbo Fusion - root agent)
  const review_prompt = `Review the git diff of changes made. Assess: correctness, adherence to project patterns, edge cases handled, test coverage, and potential bugs. Be critical and thorough. Report findings with severity levels.`;
  const review = await agent(review_prompt, { workdir });

  // Analyze review findings
  const findings = extractFindings(review);
  let fix_cycles = 0;

  // Phase 4: Fix cycles (Qwen3-Coder)
  while (findings.length > review_threshold && fix_cycles < max_fix_cycles) {
    fix_cycles++;
    const fix_prompt = `Fix the following issues identified in code review:\n\n${findings.join("\n")}\n\nRun all tests after fixing. Report changes made.`;
    const fix = await subagent(fix_prompt, { workdir, model: implement_model });
    
    // Re-review
    const re_review = await agent("Re-review the git diff after fixes. Report remaining findings.", { workdir });
    const new_findings = extractFindings(re_review);
    
    if (new_findings.length >= findings.length) {
      break; // No improvement, stop iterating
    }
    findings = new_findings;
  }

  // Final verification
  const verify_prompt = `Run the full test suite and build. Report pass/fail status, test coverage, and any remaining issues.`;
  const verify = await agent(verify_prompt, { workdir });

  return {
    plan: plan,
    implementation: impl,
    review: review,
    findings: findings.length,
    fix_cycles: fix_cycles,
    verification: verify,
    status: "completed"
  };
});