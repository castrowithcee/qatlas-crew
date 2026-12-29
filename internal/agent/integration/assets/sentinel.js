// The check of Sentinel: qcrew answers with nothing to allow, else with a denial.
const inCrew = () => Boolean(process.env.QCREW_PANE_ID && process.env.QCREW_SESSION);
const BLOCKED = "Qatlas Crew Sentinel blocked this call because it could not check it: ";
const HELP = ". Tell the user, who can turn Sentinel off in Settings, Sentinel, or with qcrew sentinel off.";

// check resolves to the reason to refuse the call, to nothing to let it run. Every failure refuses.
function check(tool, input, cwd) {
  return new Promise((resolve) => {
    const fail = (why) => resolve(BLOCKED + why + HELP);
    let timer;
    try {
      const payload = JSON.stringify({ hook_event_name: "PreToolUse", tool_name: tool, tool_input: input, cwd });
      const own = process.env.QCREW_BIN_PATH;
      const bin = own && existsSync(own) ? own : "qcrew";
      const child = spawn(bin, ["@COMMAND@", "@AGENT@"], { stdio: ["pipe", "pipe", "ignore"], windowsHide: true });
      const out = [];
      timer = setTimeout(() => {
        child.kill("SIGKILL");
        fail("qcrew did not answer in time");
      }, @TIMEOUT@);
      child.on("error", () => {
        clearTimeout(timer);
        fail("qcrew did not run");
      });
      child.stdout.on("data", (chunk) => out.push(chunk));
      child.on("close", (code) => {
        clearTimeout(timer);
        if (code !== 0) return fail("qcrew did not run");
        const text = Buffer.concat(out).toString("utf8").trim();
        if (!text) return resolve(undefined);
        try {
          const answer = JSON.parse(text).hookSpecificOutput;
          if (answer.permissionDecision === "deny") {
            return resolve(String(answer.permissionDecisionReason || "Qatlas Crew Sentinel blocked this call."));
          }
        } catch {}
        fail("qcrew gave an answer that is not understood");
      });
      // qcrew may end without reading, with Sentinel off.
      child.stdin.on("error", () => {});
      child.stdin.end(payload);
    } catch (error) {
      clearTimeout(timer);
      fail(String(error?.message ?? error));
    }
  });
}
