// installed by qcrew
// managed by qcrew; updating the integration overwrites this file.
// QCREW_INTEGRATION_ID=@AGENT@
// QCREW_INTEGRATION_VERSION=1
// Adapted from herdr (Apache-2.0).
// @ts-nocheck

import { spawn as start } from "node:child_process";

const ROUTE_POLL_INTERVAL_MS = 100;
const SELECTION_RETRY_DELAYS_MS = [100, 400, 1_000];

// @include report.js
// @include reportorder.js
// @include delivery.js
// @include opencode-tui1.js
// @include opencode-tui2.js

// Plain object without dependencies: OpenCode 1 and 2 have different SDKs, but
// both loaders take their own entry from it.
export default {
  id: "qcrew.opencode.session-selection",
  setup,
  tui,
};
