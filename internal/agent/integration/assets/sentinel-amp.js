// installed by qcrew
// managed by qcrew; switching Sentinel on overwrites this file.
// QCREW_SENTINEL_ID=@AGENT@
// Refuses in Qatlas Crew what Sentinel denies. Outside of Crew it does nothing.
// @ts-nocheck

import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";

// @include sentinel.js

async function judge(amp, event) {
  const root = amp.helpers.filePathFromURI(amp.system.workspaceRoot);
  if (typeof root !== "string" || !root) throw new Error("Amp names no workspace");
  const shell = amp.helpers.shellCommandFromToolCall(event);
  if (!shell) return check(event.tool, event.input, root);
  const cwd = typeof shell.dir === "string" && shell.dir ? path.resolve(root, shell.dir) : root;
  return check("Bash", { command: shell.command }, cwd);
}

export default function (amp) {
  if (!inCrew()) return;
  amp.on("tool.call", async (event) => {
    let reason;
    try {
      reason = await judge(amp, event);
    } catch (error) {
      reason = BLOCKED + String(error?.message ?? error) + HELP;
    }
    return reason ? { action: "reject-and-continue", message: reason } : { action: "allow" };
  });
}
