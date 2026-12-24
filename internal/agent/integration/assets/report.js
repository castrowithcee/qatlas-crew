// Reports go through the qcrew command, one after the other so that they arrive in order.
const inPane = () => Boolean(process.env.QCREW_PANE_ID && process.env.QCREW_SESSION);
const queue = [];
let sending = false;
let seq = Date.now() * 1000;

function send(fields) {
  const args = ["pane", "report-agent", "--source=qcrew:@AGENT@", "--agent-name=@AGENT@", `--seq=${++seq}`];
  for (const [flag, value] of Object.entries(fields)) {
    if (value) args.push(`--${flag}=${value}`);
  }
  // Only the newest of the states that still wait counts.
  const stale = fields.state ? queue.findIndex((item) => item.state) : -1;
  if (stale >= 0) queue.splice(stale, 1);
  queue.push({ state: Boolean(fields.state), args });
  if (!sending) sendNext();
}

function sendNext() {
  const item = queue.shift();
  sending = Boolean(item);
  if (!item) return;
  let done = false;
  let timer;
  const finish = () => {
    if (done) return;
    done = true;
    clearTimeout(timer);
    sendNext();
  };
  try {
    const bin = process.env.QCREW_BIN_PATH || "qcrew";
    const child = spawn(bin, item.args, { stdio: "ignore", windowsHide: true });
    child.on("error", finish);
    child.on("exit", finish);
    // Neither the child nor the timer may keep the agent from ending.
    child.unref();
    timer = setTimeout(() => child.kill(), 5000);
    timer.unref?.();
  } catch {
    finish();
  }
}
