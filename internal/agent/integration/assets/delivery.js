// "qcrew pane report-agent" always ends with 0 and tells on stderr why a report
// was not delivered. report.js runs this spawn, which watches for that.
let lastDelivery = Promise.resolve(false);

function spawn(bin, args, options) {
  const child = start(bin, args, { ...options, stdio: ["ignore", "ignore", "pipe"] });
  let delivered = true;
  const failed = () => (delivered = false);
  child.stderr?.on("data", failed);
  child.stderr?.unref?.();
  child.on("error", failed);
  lastDelivery = new Promise((resolve) => child.on("close", (_code, signal) => resolve(delivered && !signal)));
  return child;
}

// Reports the selection of a session, or with a state what it does, unless that
// is out of date by now. It is false if the report did not arrive.
async function deliver(sessionID, state, isCurrent) {
  if (!isCurrent()) return false;
  lastDelivery = Promise.resolve(false);
  await report(state === undefined
    ? { "session-id": sessionID, start: "select" }
    : { state, "session-id": sessionID });
  return lastDelivery;
}
