"""Hermes plugin installed by qcrew to report which session runs in a pane."""

# managed by qcrew; updating the integration overwrites this file.
# QCREW_INTEGRATION_ID=@AGENT@
# QCREW_INTEGRATION_VERSION=1
# Adapted from herdr (Apache-2.0).

from __future__ import annotations

import os
import subprocess
import time

_INTERACTIVE_PLATFORMS = {"cli", "tui", "desktop", "acp"}


def _send_session(session_id: str, start: str) -> None:
    if not os.environ.get("QCREW_PANE_ID") or not os.environ.get("QCREW_SESSION"):
        return
    command = [
        os.environ.get("QCREW_BIN_PATH") or "qcrew",
        "pane",
        "report-agent",
        "--source=qcrew:@AGENT@",
        "--agent-name=@AGENT@",
        f"--seq={time.time_ns()}",
        f"--session-id={session_id}",
        f"--start={start}",
    ]
    kwargs = {"stdin": subprocess.DEVNULL, "stdout": subprocess.DEVNULL, "stderr": subprocess.DEVNULL}
    if os.name == "nt":
        kwargs["creationflags"] = subprocess.CREATE_NO_WINDOW
    try:
        # Not waited for: the sequence number keeps the order.
        subprocess.Popen(command, **kwargs)
    except Exception:
        pass


def _report_session(start: str, **kwargs) -> None:
    if kwargs.get("platform") not in _INTERACTIVE_PLATFORMS:
        return
    session_id = kwargs.get("session_id")
    if isinstance(session_id, str) and session_id:
        _send_session(session_id, start)


def _session_started(**kwargs) -> None:
    _report_session("startup", **kwargs)


def _session_reset(**kwargs) -> None:
    _report_session("new", **kwargs)


def _session_observed(**kwargs) -> None:
    if kwargs.get("platform") == "cli":
        _report_session("resume", **kwargs)


def register(ctx):
    ctx.register_hook("on_session_start", _session_started)
    ctx.register_hook("on_session_reset", _session_reset)
    ctx.register_hook("pre_llm_call", _session_observed)
