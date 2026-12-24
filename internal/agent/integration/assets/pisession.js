let sessionRef = {};

function updateSessionRef(ctx) {
  const read = (name) => {
    try {
      const value = ctx?.sessionManager?.[name]?.();
      return typeof value === "string" ? value : "";
    } catch {
      return "";
    }
  };
  const file = read("getSessionFile");
  sessionRef = path.posix.isAbsolute(file) || path.win32.isAbsolute(file)
    ? { "session-path": file }
    : { "session-id": read("getSessionId") };
}

function reportSession(start) {
  if (Object.values(sessionRef).some(Boolean)) send({ ...sessionRef, start });
}

function reportState(state) {
  send({ ...sessionRef, state });
}
