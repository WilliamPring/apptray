// 3-Model Development Workflow Plugin for DeepSeek Harness
// Orchestrates plan → implement → review → fix cycles across models

export { registerTool } from "@dsh/plugin-api";

// Register the workflow tool
import "./tools/workflow-3model.js";