// Stands in for node:child_process: every spawn is a run of "qcrew pane
// report-agent" that the tests can hold, fail or let hang.
import { EventEmitter } from "node:events";

export const fake = { reports: [], held: [], hold: false, fail: false, hang: false, running: 0, spawned: 0 };

function parse(args) {
  const agent = args.find((arg) => arg.startsWith("--agent-name="))?.split("=")[1];
  if (args[0] !== "pane" || args[1] !== "report-agent" || args[2] !== `--source=qcrew:${agent}`) {
    throw new Error(`unexpected report ${args.join(" ")}`);
  }
  const report = { agent };
  for (const arg of args.slice(4)) {
    const at = arg.indexOf("=");
    report[{ "--session-id": "session" }[arg.slice(0, at)] ?? arg.slice(2, at)] = arg.slice(at + 1);
  }
  report.seq = Number(report.seq);
  return report;
}

export function spawn(_bin, args) {
  const child = new EventEmitter();
  child.stderr = new EventEmitter();
  child.unref = () => {};
  let done = false;
  const end = (signal) => {
    if (done) return;
    done = true;
    fake.running--;
    child.emit("exit", signal ? null : 0, signal);
    child.emit("close", signal ? null : 0, signal);
  };
  child.kill = () => end("SIGTERM");
  const run = () => {
    if (fake.fail) child.stderr.emit("data", "no server\n");
    else fake.reports.push(parse(args));
    end(null);
  };
  fake.running++;
  fake.spawned++;
  if (fake.hang) return child;
  if (fake.hold) fake.held.push(run);
  else setImmediate(run);
  return child;
}

export function release() {
  fake.hold = false;
  for (const run of fake.held.splice(0)) run();
}
