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

const retryableError =
  /overloaded|provider.?returned.?error|rate.?limit|too many requests|429|500|502|503|504|service.?unavailable|server.?error|internal.?error|network.?error|connection.?error|connection.?refused|connection.?lost|websocket.?closed|websocket.?error|other side closed|fetch failed|upstream.?connect|reset before headers|socket hang up|ended without|http2 request did not get a response|timed? out|timeout|terminated|retry delay/i;

function duration(name, fallback) {
  const parsed = Number.parseInt(process.env[name] ?? "", 10);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback;
}

function endedWithRetryableError(event) {
  const messages = Array.isArray(event?.messages) ? event.messages : [];
  const last = messages.findLast((message) => message?.role === "assistant");
  return last?.stopReason === "error" && retryableError.test(String(last.errorMessage ?? ""));
}

export default function (pi) {
  // OMP sets OMPCODE in every shell it starts: an omp in one of them is not the agent of the pane.
  if (!inPane() || process.env.OMPCODE === "1") return;

  const idleDebounce = duration("QCREW_OMP_IDLE_DEBOUNCE_MS", 250);
  const retryGrace = duration("QCREW_OMP_RETRY_GRACE_MS", 2500);
  let active = false;
  let retrying = false;
  let failed = false;
  let blocked = 0;
  let last;
  let idleTimer;
  let retryTimer;
  let root = false;

  function publish(force) {
    const state = blocked > 0 || failed ? "blocked" : active || retrying ? "working" : "idle";
    if (!force && state === last) return;
    last = state;
    reportState(state);
  }

  function clearPending() {
    clearTimeout(idleTimer);
    clearTimeout(retryTimer);
  }

  function clearFailure() {
    retrying = false;
    failed = false;
  }

  function later(run, ms) {
    const timer = setTimeout(run, ms);
    timer.unref?.();
    return timer;
  }

  function activate(ctx, start = "startup") {
    if (ctx?.hasUI !== true) return false;
    root = true;
    updateSessionRef(ctx);
    reportSession(start);
    return true;
  }

  const isRoot = (ctx) => root || activate(ctx);

  function block() {
    clearPending();
    blocked += 1;
    publish();
  }

  function unblock() {
    blocked = Math.max(0, blocked - 1);
    publish();
  }

  // The event other extensions already use to say that they wait for the user.
  pi.events.on("herdr:blocked", (data) => {
    if (!root) return;
    if (data?.active) block();
    else unblock();
  });

  pi.on("session_start", (_event, ctx) => {
    if (!activate(ctx)) return;
    // A reload can replace this extension mid-run without another agent_start.
    active = ctx?.isIdle?.() === false;
    publish(true);
  });

  pi.on("session_switch", (event, ctx) => {
    if (!activate(ctx, event?.reason || "resume")) return;
    clearPending();
    clearFailure();
    active = false;
    blocked = 0;
    publish(true);
  });

  pi.on("agent_start", (_event, ctx) => {
    if (!isRoot(ctx)) return;
    updateSessionRef(ctx);
    reportSession("startup");
    clearPending();
    clearFailure();
    active = true;
    publish();
  });

  pi.on("tool_approval_requested", (_event, ctx) => {
    if (isRoot(ctx)) block();
  });

  pi.on("tool_approval_resolved", (_event, ctx) => {
    if (isRoot(ctx)) unblock();
  });

  pi.on("tool_execution_start", (event, ctx) => {
    if (event?.toolName === "ask" && isRoot(ctx)) block();
  });

  pi.on("tool_execution_end", (event, ctx) => {
    if (event?.toolName === "ask" && isRoot(ctx)) unblock();
  });

  pi.on("agent_end", (event) => {
    // A late second end must not cancel the hold for a retry, and a scheduled continuation is no end.
    if (!root || !active || event?.willContinue === true) return;
    active = false;
    clearPending();
    clearFailure();
    if (!endedWithRetryableError(event)) {
      idleTimer = later(() => publish(), idleDebounce);
      return;
    }
    retrying = true;
    publish();
    retryTimer = later(() => {
      retrying = false;
      failed = true;
      publish();
    }, retryGrace);
  });

  pi.on("session_shutdown", () => {
    if (root) clearPending();
  });
}
