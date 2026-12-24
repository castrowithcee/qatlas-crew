#!/bin/sh
# installed by qcrew
# managed by qcrew; updating the integration overwrites this file.
# QCREW_INTEGRATION_ID=@AGENT@
# QCREW_INTEGRATION_VERSION=1
# Adapted from herdr (Apache-2.0).

# Read the input even when there is nothing to report, so the agent can write it.
if [ -z "${QCREW_PANE_ID:-}" ] || [ -z "${QCREW_SESSION:-}" ]; then
  cat >/dev/null 2>&1
  exit 0
fi
bin="${QCREW_BIN_PATH:-}"
[ -x "$bin" ] || bin=qcrew
"$bin" pane report-agent --hook @AGENT@ >/dev/null 2>&1
exit 0
