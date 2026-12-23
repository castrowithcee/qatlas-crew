// installed by qcrew
// managed by qcrew; updating the integration overwrites this file.
// QCREW_INTEGRATION_ID=@AGENT@
// QCREW_INTEGRATION_VERSION=1
// Adapted from herdr (Apache-2.0).
// @ts-nocheck

import { spawn } from "node:child_process";
import path from "node:path";

// @include report.js
// @include pisession.js

export default function (pi) {
  if (!inPane()) return;

  let active = false;
  let blocked = 0;
  let last;
  let root = false;

  function publish(force) {
    const state = blocked > 0 ? "blocked" : active ? "working" : "idle";
    if (!force && state === last) return;
    last = state;
    reportState(state);
  }

  // The event other extensions already use to say that they wait for the user.
  pi.events.on("herdr:blocked", (data) => {
    if (!root) return;
    blocked = data?.active ? blocked + 1 : Math.max(0, blocked - 1);
    publish();
  });

  pi.on("session_start", (event, ctx) => {
    // Other modes have no terminal, and RPC still has a UI.
    if (ctx?.mode !== "tui") return;
    root = true;
    updateSessionRef(ctx);
    reportSession(event?.reason);
    // A reload can replace this extension mid-run without another agent_start.
    active = ctx?.isIdle?.() === false;
    publish(true);
  });

  pi.on("agent_start", (_event, ctx) => {
    if (!root) return;
    updateSessionRef(ctx);
    reportSession();
    active = true;
    publish();
  });

  pi.on("agent_settled", (_event, ctx) => {
    if (!root || ctx?.isIdle?.() !== true) return;
    active = false;
    publish();
  });
}
