// installed by qcrew
// managed by qcrew; switching Sentinel on overwrites this file.
// QCREW_SENTINEL_ID=@AGENT@
// Refuses in Qatlas Crew what Sentinel denies. Outside of Crew it does nothing.
// @ts-nocheck

import { spawn } from "node:child_process";
import { existsSync } from "node:fs";

// @include sentinel.js

export default function (pi) {
  if (!inCrew()) return;
  pi.on("tool_call", async (event, ctx) => {
    let reason;
    try {
      const shell = event.toolName === "bash" || event.toolName === "powershell";
      reason = await check(shell ? "Bash" : event.toolName, event.input, ctx.cwd);
    } catch (error) {
      reason = BLOCKED + String(error?.message ?? error) + HELP;
    }
    if (reason) return { block: true, reason };
  });
}
