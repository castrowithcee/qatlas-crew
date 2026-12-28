"""Hermes plugin installed by qcrew: it refuses in Qatlas Crew what Sentinel denies.

Outside of Crew it does nothing. The lookup of the working directory is adapted
from the Hermes plugin of cc-safety-net (MIT).
"""

# managed by qcrew; switching Sentinel on overwrites this file.
# QCREW_SENTINEL_ID=@AGENT@

from __future__ import annotations

import json
import os
import subprocess

TIMEOUT_SECONDS = @TIMEOUT@ / 1000


def _block(why):
    return {
        "action": "block",
        "message": "Qatlas Crew Sentinel blocked this call because it could not check it: " + why
        + ". Tell the user, who can turn Sentinel off in Settings, Sentinel, or with qcrew sentinel off.",
    }


def _cwd(tool_name, task_id):
    """The folder Hermes runs the command in, or resolves the paths of a tool against."""
    if tool_name == "terminal":
        from tools.approval import get_current_session_key
        from tools.terminal_tool import get_session_cwd

        return (
            get_session_cwd(get_current_session_key(default="") or (task_id or ""))
            or os.environ.get("TERMINAL_CWD")
            or os.getcwd()
        )
    from tools.file_tools import _resolve_base_dir

    return str(_resolve_base_dir(task_id or "default"))


def _check(tool_name, args, session_id, task_id):
    payload = json.dumps(
        {
            "hook_event_name": "pre_tool_call",
            "tool_name": tool_name,
            "tool_input": args,
            "session_id": session_id if isinstance(session_id, str) else "",
            "cwd": _cwd(tool_name, task_id),
        }
    )
    own = os.environ.get("QCREW_BIN_PATH")
    done = subprocess.run(
        [own if own and os.path.isfile(own) else "qcrew", "@COMMAND@", "@AGENT@"],
        input=payload,
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        encoding="utf-8",
        errors="replace",
        timeout=TIMEOUT_SECONDS,
        creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
    )
    if done.returncode != 0:
        return _block("qcrew did not run")
    answer = done.stdout.strip()
    if not answer:
        return None
    directive = json.loads(answer)
    if directive.get("action") == "block" and directive.get("message"):
        return directive
    return _block("qcrew gave an answer that is not understood")


def _pre_tool_call(tool_name="", args=None, session_id="", task_id="", **_):
    if not os.environ.get("QCREW_PANE_ID") or not os.environ.get("QCREW_SESSION"):
        return None
    try:
        return _check(tool_name, args, session_id, task_id)
    except Exception as error:
        return _block("%s: %s" % (type(error).__name__, error))


def register(ctx):
    ctx.register_hook("pre_tool_call", _pre_tool_call)
