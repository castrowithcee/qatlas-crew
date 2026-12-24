// installed by qcrew
// managed by qcrew; updating the integration overwrites this file.
// QCREW_INTEGRATION_ID=@AGENT@
// QCREW_INTEGRATION_VERSION=1
// Adapted from herdr (Apache-2.0).
// @ts-nocheck

import { spawn } from "node:child_process";

// @include report.js
// @include reportorder.js

function sessionIDFromProperties(properties) {
  return typeof properties?.sessionID === "string" && properties.sessionID
    ? properties.sessionID
    : undefined;
}

function stateFromSessionStatus(status) {
  if (typeof status !== "string") {
    return undefined;
  }
  switch (status.toLowerCase()) {
    case "idle":
      return "idle";
    case "active":
    case "busy":
    case "pending":
    case "running":
    case "streaming":
    case "working":
      return "working";
    default:
      return undefined;
  }
}

function reportSession(sessionID) {
  if (!sessionID) {
    return Promise.resolve();
  }
  return report({ "session-id": sessionID, start: "startup" });
}

function reportState(state, sessionID) {
  return report({ state, "session-id": sessionID });
}

export const QcrewAgentStatePlugin = async () => {
  if (!inPane()) {
    return {};
  }

  return {
    "chat.message": async (input) => {
      const sessionID = sessionIDFromProperties(input);
      await reportState("working", sessionID);
    },
    event: async ({ event }) => {
      const type = event?.type;
      const properties = event?.properties ?? {};
      const sessionID = sessionIDFromProperties(properties);

      switch (type) {
        case "session.created":
        case "session.updated":
          await reportSession(sessionID);
          break;
        case "session.status": {
          const state = stateFromSessionStatus(properties.status);
          if (state) {
            await reportState(state, sessionID);
          } else {
            await reportSession(sessionID);
          }
          break;
        }
        case "tool.execute.before":
        case "tool.execute.after":
        case "permission.replied":
        case "question.replied":
        case "question.rejected":
        case "session.compacted":
          await reportState("working", sessionID);
          break;
        case "permission.asked":
        case "question.asked":
        case "session.error":
          await reportState("blocked", sessionID);
          break;
        case "session.idle":
          await reportState("idle", sessionID);
          break;
        case "session.deleted":
          break;
        default:
          break;
      }
    },
  };
};
