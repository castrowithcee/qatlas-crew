// installed by qcrew
// managed by qcrew; switching Sentinel on overwrites this file.
// QCREW_SENTINEL_ID=@AGENT@
// Refuses in Qatlas Crew what Sentinel denies. Outside of Crew it does nothing.
// @ts-nocheck

import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import os from "node:os";
import path from "node:path";

// @include sentinel.js

// The tools that run a command: "bash" in OpenCode 1, "shell" in OpenCode 2.
const SHELL_TOOLS = new Set(["bash", "shell"]);

async function guard(tool, input, directory) {
  if (typeof directory !== "string" || !directory) throw new Error(BLOCKED + "OpenCode names no folder" + HELP);
  let name = tool;
  let args = input;
  let cwd = directory;
  if (SHELL_TOOLS.has(tool)) {
    name = "Bash";
    const workdir = input?.workdir;
    if (typeof workdir === "string" && workdir) {
      cwd = path.resolve(directory, workdir.replace(/^~(?=$|[\/\\])/, os.homedir()));
    }
  } else if (tool === "opencode_worktree_remove" && input?.force === true) {
    name = "Bash";
    const quoted = "'" + String(input.directory ?? "").replaceAll("'", "'\\''") + "'";
    args = { command: "git worktree remove --force -- " + quoted };
  }
  const reason = await check(name, args, cwd);
  if (reason) throw new Error(reason);
}

export default {
  id: "qcrew.sentinel",
  // OpenCode 1.
  async server({ directory }) {
    if (!inCrew()) return {};
    return { "tool.execute.before": (input, output) => guard(input.tool, output.args, directory) };
  },
  // OpenCode 2.
  async setup(ctx) {
    if (!inCrew()) return;
    await ctx.tool.hook("execute.before", (event) => guard(event.tool, event.input, ctx.location?.directory));
  },
};
