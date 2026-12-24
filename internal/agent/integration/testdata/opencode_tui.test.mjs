// Cases adapted from herdr (src/integration/assets/opencode, Apache-2.0, see
// THIRD_PARTY_NOTICES.md).
import { fake, release } from "./fakeqcrew.mjs";
import { expect, run, test, until } from "./harness.mjs";

const activeDisposers = [];
let copy = 0;
const loadPlugin = async () => (await import(`./tui.mjs?test=${++copy}`)).default;
const states = () => fake.reports.filter((r) => r.state).map((r) => r.state);
const selections = () => fake.reports.filter((r) => r.start === "select");
const only = (session) => fake.reports.every((r) => r.session === session);

// settle waits until all is sent and nothing new has been for longer than the
// plugin takes to look at the route again.
async function settle() {
  let sent = fake.spawned;
  let since = Date.now();
  await until(() => {
    if (fake.running || fake.spawned !== sent) [sent, since] = [fake.spawned, Date.now()];
    return Date.now() - since >= 150;
  });
}

// witness lets the time pass in which a plugin that still runs would act.
async function witness(time = 250) {
  const from = Date.now();
  await until(() => Date.now() - from >= time);
}

function fakeApi() {
  const sessions = new Map();
  const statuses = {};
  const permissions = [];
  const questions = [];
  const messages = new Map();
  const listeners = new Map();
  const calls = [];
  let current = { name: "home" };
  let dispose;
  activeDisposers.push(() => dispose?.());

  return {
    statuses, permissions, questions, messages, listeners, calls,
    emit(type, properties) {
      for (const receive of listeners.get(type) ?? []) receive({ type, properties });
    },
    api: {
      client: {
        session: {
          async get({ sessionID }) {
            calls.push(`get:${sessionID}`);
            const data = sessions.get(sessionID);
            if (!data) throw new Error("session not found");
            return { data };
          },
          async status() { calls.push("status"); return { data: { ...statuses } }; },
          async message({ messageID }) {
            calls.push(`message:${messageID}`);
            const data = messages.get(messageID);
            if (!data) throw new Error("message unavailable");
            return { data };
          },
        },
        permission: { async list() { return { data: [...permissions] }; } },
        question: { async list() { return { data: [...questions] }; } },
      },
      event: {
        on(type, receive) {
          if (!listeners.has(type)) listeners.set(type, new Set());
          listeners.get(type).add(receive);
          return () => listeners.get(type).delete(receive);
        },
      },
      route: {
        get current() {
          return current;
        },
      },
      state: {
        session: {
          get(sessionID) {
            return sessions.get(sessionID);
          },
        },
      },
      lifecycle: {
        onDispose(handler) {
          dispose = handler;
          return () => {};
        },
      },
    },
    addSession(session) {
      sessions.set(session.id, session);
    },
    select(sessionID) {
      current = { name: "session", params: { sessionID } };
    },
    home() { current = { name: "home" }; },
    dispose() {
      dispose?.();
    },
  };
}

test("reports a root session when only the local route changes", async () => {
  const plugin = await loadPlugin();
  const tui = fakeApi();
  tui.addSession({ id: "session-a" });
  await plugin.tui(tui.api);

  tui.select("session-a");
  await until(() => fake.reports.length >= 1);

  expect(fake.reports[0].session).toBe("session-a");
  expect(fake.reports[0].start).toBe("select");
  expect(fake.reports[0].state).toBe(undefined);
});

test("retries an initial selection while Herdr detects the process", async () => {
  const plugin = await loadPlugin();
  const tui = fakeApi();
  tui.addSession({ id: "session-a" });
  tui.select("session-a");

  await plugin.tui(tui.api);
  await until(() => selections().length >= 2);
  expect(selections().every((r) => r.session === "session-a")).toBe(true);
});

test("does not report root sessions not selected by this TUI", async () => {
  const plugin = await loadPlugin();
  const tui = fakeApi();
  tui.addSession({ id: "session-a" });
  tui.addSession({ id: "session-b" });
  tui.select("session-a");
  await plugin.tui(tui.api);

  await settle();
  expect(fake.reports.length > 0 && only("session-a")).toBe(true);
});

test("does not replace the root session with a selected child session", async () => {
  const plugin = await loadPlugin();
  const tui = fakeApi();
  tui.addSession({ id: "root-session" });
  tui.addSession({ id: "child-session", parentID: "root-session" });
  tui.select("root-session");
  await plugin.tui(tui.api);
  await settle();

  tui.select("child-session");
  await settle();
  expect(fake.reports.length > 0 && only("root-session")).toBe(true);
});

test("stops route polling when the TUI plugin is disposed", async () => {
  const plugin = await loadPlugin();
  const tui = fakeApi();
  tui.addSession({ id: "session-a" });
  await plugin.tui(tui.api);
  tui.dispose();
  tui.select("session-a");
  await witness();
  expect(fake.spawned).toBe(0);
});

function v2Api() {
  const sessions = new Map([
    ["a", { id: "a" }],
    ["b", { id: "b" }],
    ["child", { id: "child", parentID: "a" }],
  ]);
  let route = { type: "session", sessionID: "a" };
  const listeners = new Set();
  const permissions = new Map();
  const forms = new Map();
  return {
    api: {
      ui: { router: { current: () => route } },
      data: {
        session: {
          get: (id) => sessions.get(id),
          family: () => [...sessions.keys()],
          status: () => "idle",
          permission: { list: (id) => permissions.get(id) },
          form: { list: (id) => forms.get(id) },
        },
        listen: (handler) => {
          listeners.add(handler);
          return () => listeners.delete(handler);
        },
      },
    },
    select(sessionID) { route = { type: "session", sessionID }; },
    home() { route = { type: "home", sessionID: "" }; },
    emit(type, data) {
      for (const listener of listeners) listener({ details: { type, data } });
    },
    listeners,
    sessions,
    permissions,
    forms,
  };
}


function familyApi() {
  const tui = fakeApi();
  tui.addSession({ id: "root" });
  tui.addSession({ id: "child", parentID: "root" });
  tui.addSession({ id: "sibling", parentID: "root" });
  tui.addSession({ id: "grandchild", parentID: "child" });
  tui.addSession({ id: "other" });
  tui.select("root");
  return tui;
}

test("V1 hydrates active descendants and keeps working until the whole family settles", async () => {
  const tui = familyApi();
  tui.statuses.child = { type: "busy" };
  tui.statuses.grandchild = { type: "retry" };
  tui.statuses.other = { type: "busy" };
  await (await loadPlugin()).tui(tui.api);
  await settle();
  expect(states().at(-1)).toBe("working");
  tui.emit("session.status", { sessionID: "child", status: { type: "idle" } });
  await settle();
  expect(states().at(-1)).toBe("working");
  tui.emit("session.status", { sessionID: "grandchild", status: { type: "idle" } });
  await settle();
  expect(states().at(-1)).toBe("idle");
  expect(only("root")).toBe(true);
});

test("V1 retains sibling blockers and cancellation does not finish an active parent", async () => {
  const tui = familyApi();
  tui.statuses.root = { type: "busy" };
  await (await loadPlugin()).tui(tui.api);
  await settle();
  tui.emit("permission.asked", { id: "p", sessionID: "child" });
  tui.emit("question.asked", { id: "q", sessionID: "sibling", tool: { messageID: "m", callID: "call" } });
  await settle();
  expect(states().at(-1)).toBe("blocked");
  tui.emit("permission.replied", { requestID: "p", sessionID: "child" });
  await settle();
  expect(states().at(-1)).toBe("blocked");
  tui.emit("session.idle", { sessionID: "sibling" });
  await settle();
  expect(states().at(-1)).toBe("blocked");
  tui.emit("message.part.updated", { part: {
    type: "tool", sessionID: "sibling", messageID: "m", callID: "call", state: { status: "error" },
  } });
  await settle();
  expect(states().at(-1)).toBe("working");
  tui.emit("session.idle", { sessionID: "root" });
  await settle();
  expect(states().at(-1)).toBe("idle");
});

test("V1 hydration rejects aborted tool requests even if their session is busy again", async () => {
  for (const kind of ["permissions", "questions"]) {
    const tui = familyApi();
    tui.statuses.child = { type: "busy" };
    tui[kind].push({ id: "stale", sessionID: "child", tool: { messageID: "m", callID: "call" } });
    tui.messages.set("m", { info: { error: { name: "MessageAbortedError" } }, parts: [
      { type: "tool", callID: "call", state: { status: "error" } },
    ] });
    await (await loadPlugin()).tui(tui.api);
    await settle();
    expect(states().at(-1)).toBe("working");
    tui.dispose();
  }
});

test("V1 validates pending tools instead of assuming an idle owner has no requests", async () => {
  const tui = familyApi();
  tui.permissions.push({ id: "pending", sessionID: "child", tool: { messageID: "m", callID: "call" } });
  tui.messages.set("m", { parts: [{ type: "tool", callID: "call", state: { status: "running" } }] });
  await (await loadPlugin()).tui(tui.api);
  await settle();
  expect(states().at(-1)).toBe("blocked");
  tui.emit("message.part.updated", { part: {
    type: "tool", sessionID: "child", messageID: "m", callID: "call", state: { status: "error" },
  } });
  await settle();
  expect(states().at(-1)).toBe("idle");
});

test("V1 replays completion and replies over a late initial snapshot", async () => {
  const tui = familyApi();
  let resolveStatus;
  tui.api.client.session.status = () => new Promise((resolve) => { resolveStatus = resolve; });
  tui.permissions.push({ id: "p", sessionID: "child" });
  await (await loadPlugin()).tui(tui.api);
  await settle();
  expect(states()).not.toContain("idle");
  tui.emit("session.idle", { sessionID: "child" });
  tui.emit("permission.replied", { sessionID: "child", requestID: "p" });
  resolveStatus({ data: { child: { type: "busy" } } });
  await settle();
  expect(states().at(-1)).toBe("idle");
});

test("V1 retains replies received between failed hydration and its retry", async () => {
  const tui = familyApi();
  tui.permissions.push({ id: "p", sessionID: "child" });
  const status = tui.api.client.session.status;
  tui.api.client.session.status = async () => {
    tui.api.client.session.status = status;
    throw new Error("temporarily unavailable");
  };
  await (await loadPlugin()).tui(tui.api);
  await settle();
  tui.emit("permission.replied", { sessionID: "child", requestID: "p" });
  await until(() => states().at(-1) === "idle");
  expect(states()).not.toContain("blocked");
});

test("V1 deleted sessions cannot return through a late hydration snapshot", async () => {
  const tui = familyApi();
  let resolveStatus;
  tui.api.client.session.status = () => new Promise((resolve) => { resolveStatus = resolve; });
  tui.permissions.push({ id: "p", sessionID: "child" });
  await (await loadPlugin()).tui(tui.api);
  await settle();
  tui.emit("session.deleted", { info: { id: "child", parentID: "root" } });
  resolveStatus({ data: { child: { type: "busy" } } });
  await settle();
  expect(states().at(-1)).toBe("idle");
});

test("V1 ignores stale hydration across A/B/A route changes and disposal", async () => {
  const tui = familyApi();
  let resolveOld;
  const status = tui.api.client.session.status;
  tui.api.client.session.status = () => {
    tui.api.client.session.status = status;
    return new Promise((resolve) => { resolveOld = resolve; });
  };
  await (await loadPlugin()).tui(tui.api);
  tui.select("other");
  tui.emit("session.updated", { info: { id: "other" } });
  await settle();
  tui.select("root");
  tui.emit("session.updated", { info: { id: "root" } });
  await settle();
  fake.reports.length = 0;
  resolveOld({ data: { root: { type: "busy" } } });
  await settle();
  expect(states()).not.toContain("working");
  tui.dispose();
  expect([...tui.listeners.values()].every((set) => set.size === 0)).toBe(true);
});

test("V1 a directly attached child owns its descendants, not its parent or siblings", async () => {
  const tui = familyApi();
  tui.select("child");
  tui.statuses.root = { type: "busy" };
  tui.statuses.sibling = { type: "busy" };
  await (await loadPlugin()).tui(tui.api);
  await settle();
  expect(states().at(-1)).toBe("idle");
  tui.emit("session.status", { sessionID: "grandchild", status: { type: "busy" } });
  await settle();
  expect(states().at(-1)).toBe("working");
  tui.select("grandchild");
  tui.emit("session.updated", { info: { id: "grandchild", parentID: "child" } });
  await settle();
  expect(only("child")).toBe(true);
});

test("V1 a terminal tool event during hydration cannot revive a cancelled blocker", async () => {
  const tui = familyApi();
  tui.questions.push({ id: "q", sessionID: "child", tool: { messageID: "m", callID: "call" } });
  let resolveMessage;
  tui.api.client.session.message = () => new Promise((resolve) => { resolveMessage = resolve; });
  await (await loadPlugin()).tui(tui.api);
  await settle();
  tui.emit("message.part.updated", { part: {
    type: "tool", sessionID: "child", messageID: "m", callID: "call", state: { status: "error" },
  } });
  resolveMessage({ data: { parts: [{ type: "tool", callID: "call", state: { status: "running" } }] } });
  await settle();
  expect(states().at(-1)).toBe("idle");
});

test("V1 unknown tool evidence remains blocked and retries failed message reads", async () => {
  const tui = familyApi();
  tui.permissions.push({ id: "p", sessionID: "child", tool: { messageID: "m", callID: "call" } });
  await (await loadPlugin()).tui(tui.api);
  await settle();
  expect(states().at(-1)).toBe("blocked");
  tui.messages.set("m", { parts: [{ type: "tool", callID: "call", state: { status: "error" } }] });
  await until(() => states().at(-1) === "idle");
});

test("V1 request validation matches the exact tool and deduplicates message reads", async () => {
  const tui = familyApi();
  tui.permissions.push({ id: "p", sessionID: "child", tool: { messageID: "m", callID: "running" } });
  tui.questions.push({ id: "q", sessionID: "child", tool: { messageID: "m", callID: "finished" } });
  tui.messages.set("m", { parts: [
    { type: "tool", callID: "running", state: { status: "running" } },
    { type: "tool", callID: "finished", state: { status: "completed" } },
  ] });
  await (await loadPlugin()).tui(tui.api);
  await settle();
  expect(states().at(-1)).toBe("blocked");
  expect(tui.calls.filter((call) => call === "message:m")).toHaveLength(1);
  tui.emit("permission.replied", { sessionID: "child", requestID: "p" });
  await settle();
  expect(states().at(-1)).toBe("idle");
});

test("V1 reselecting an aborted request does not resurrect it or poll completed tools", async () => {
  const tui = familyApi();
  tui.permissions.push({ id: "p", sessionID: "child", tool: { messageID: "m", callID: "call" } });
  tui.messages.set("m", { parts: [{ type: "tool", callID: "call", state: { status: "error" } }] });
  await (await loadPlugin()).tui(tui.api);
  await settle();
  tui.select("other");
  tui.emit("session.updated", { info: { id: "other" } });
  await settle();
  tui.select("root");
  tui.emit("session.updated", { info: { id: "root" } });
  await settle();
  expect(states()).not.toContain("blocked");
  const reads = tui.calls.length;
  await witness(650);
  expect(tui.calls).toHaveLength(reads);
});

test("V1 home and selected-session deletion settle authority and retry a dropped idle report", async () => {
  for (const action of ["home", "delete"]) {
    const tui = familyApi();
    tui.statuses.root = { type: "busy" };
    await (await loadPlugin()).tui(tui.api);
    await settle();
    expect(states().at(-1)).toBe("working");
    fake.fail = true;
    const before = fake.spawned;
    if (action === "home") {
      tui.home();
      tui.emit("session.updated", { info: { id: "root" } });
    } else tui.emit("session.deleted", { info: { id: "root" } });
    await until(() => fake.spawned > before);
    await settle();
    fake.fail = false;
    await until(() => states().at(-1) === "idle");
    tui.dispose();
  }
});

test("V1 a delayed home settlement cannot overwrite the next selected session", async () => {
  const tui = familyApi();
  tui.statuses.root = { type: "busy" };
  await (await loadPlugin()).tui(tui.api);
  await settle();
  fake.reports.length = 0;
  fake.hold = true;
  tui.home();
  tui.emit("session.updated", { info: { id: "root" } });
  await until(() => fake.held.length === 1);
  tui.select("other");
  tui.emit("session.updated", { info: { id: "other" } });
  release();
  await settle();
  // The settlement was on its way, what waited behind it is of the new session.
  expect(fake.reports.length > 1 && fake.reports.slice(1).every((r) => r.session === "other")).toBe(true);
  expect(states().at(-1)).toBe("idle");
});

test("V2 ignores events without data", async () => {
  const plugin = await loadPlugin();
  const tui = v2Api();
  const dispose = await plugin.setup(tui.api);
  activeDisposers.push(dispose);
  // The last retry of the selection repeats the state, however slow the machine is.
  await until(() => states().length === 4);
  fake.reports.length = 0;
  tui.emit("legacy.event");
  tui.emit("session.execution.started", { sessionID: "a" });
  await settle();
  expect(states()).toEqual(["working"]);
});

test("V2 completes and interrupts without legacy idle events", async () => {
  for (const terminal of ["succeeded", "interrupted", "failed"]) {
    const plugin = await loadPlugin();
    const tui = v2Api();
    const dispose = await plugin.setup(tui.api);
    activeDisposers.push(dispose);
    await settle();
    await settle();
    fake.reports.length = 0;
    tui.emit("session.execution.started", { sessionID: "a" });
    await until(() => states().at(-1) === "working");
    tui.emit(`session.execution.${terminal}`, { sessionID: "a" });
    const last = terminal === "failed" ? "blocked" : "idle";
    await until(() => states().at(-1) === last);
    dispose();
  }
});

test("V2 aggregates root and child blockers and ignores other roots and child completion", async () => {
  const plugin = await loadPlugin();
  const tui = v2Api();
  const dispose = await plugin.setup(tui.api);
  activeDisposers.push(dispose);
  await settle();
  fake.reports.length = 0;
  tui.emit("session.execution.started", { sessionID: "a" });
  tui.emit("permission.asked", { sessionID: "a", id: "permission-a" });
  tui.emit("form.created", { form: { sessionID: "child", id: "form-child" } });
  tui.emit("permission.replied", { sessionID: "a", requestID: "permission-a" });
  tui.emit("session.execution.succeeded", { sessionID: "child" });
  tui.emit("session.execution.started", { sessionID: "b" });
  tui.emit("permission.asked", { sessionID: "b", id: "other" });
  await settle();
  expect(states().at(-1)).toBe("blocked");
  expect(only("a")).toBe(true);
  tui.emit("form.cancelled", { sessionID: "child", id: "form-child" });
  tui.emit("session.execution.succeeded", { sessionID: "a" });
  await settle();
  // A retry of the selection may repeat a state.
  expect(states().filter((s, i, all) => s !== all[i - 1]).slice(-2)).toEqual(["working", "idle"]);
});

test("V2 discards queued reports after selection changes and stops on disposal", async () => {
  const plugin = await loadPlugin();
  const tui = v2Api();
  const dispose = await plugin.setup(tui.api);
  activeDisposers.push(dispose);
  await settle();
  fake.reports.length = 0;
  tui.emit("session.execution.started", { sessionID: "a" });
  tui.select("b");
  tui.emit("session.execution.started", { sessionID: "b" });
  await settle();
  expect(only("b")).toBe(true);
  fake.reports.length = 0;
  tui.emit("session.execution.succeeded", { sessionID: "b" });
  tui.home();
  await settle();
  expect(fake.reports).toHaveLength(0);
  dispose();
  expect(tui.listeners.size).toBe(0);
  tui.select("a");
  await witness();
  expect(fake.reports).toHaveLength(0);
});

test("V2 reconciles late blocker hydration without reviving an already-replied request", async () => {
  const plugin = await loadPlugin();
  const tui = v2Api();
  const dispose = await plugin.setup(tui.api);
  activeDisposers.push(dispose);
  await settle();
  tui.permissions.set("child", [{ id: "late" }]);
  await until(() => states().at(-1) === "blocked");
  tui.emit("permission.replied", { sessionID: "child", requestID: "late" });
  await until(() => states().at(-1) === "idle");
  tui.permissions.set("child", []);
  tui.forms.set("child", [{ id: "second" }]);
  await until(() => states().at(-1) === "blocked");
  tui.sessions.delete("child");
  tui.emit("session.deleted", { sessionID: "child" });
  await settle();
  expect(states().at(-1)).toBe("idle");
});

test("V2 sends nothing that waited through a disposal or a session switch", async () => {
  for (const action of ["dispose", "switch"]) {
    const plugin = await loadPlugin();
    const tui = v2Api();
    fake.hold = true;
    fake.reports.length = 0;
    const dispose = await plugin.setup(tui.api);
    activeDisposers.push(dispose);
    await until(() => fake.held.length === 1);
    if (action === "dispose") dispose();
    else tui.select("b");
    release();
    if (action === "dispose") await witness();
    else await settle();
    expect(fake.reports.slice(1).every((r) => action === "switch" && r.session === "b")).toBe(true);
    dispose();
  }
});

test("V2 settles a report that never completes", async () => {
  const plugin = await loadPlugin();
  const tui = v2Api();
  fake.hang = true;
  const dispose = await plugin.setup(tui.api);
  activeDisposers.push(dispose);
  await until(() => fake.spawned > 1);
  dispose();
});

test("V2 resends the latest state after a failed delivery", async () => {
  const plugin = await loadPlugin();
  const tui = v2Api();
  const dispose = await plugin.setup(tui.api);
  activeDisposers.push(dispose);
  // Use up the retries of the selection, so that only the event remains.
  await until(() => selections().length >= 4);
  await settle();
  fake.reports.length = 0;
  tui.emit("session.execution.started", { sessionID: "a" });
  await until(() => states().at(-1) === "working");
  fake.fail = true;
  const before = fake.spawned;
  tui.emit("session.execution.succeeded", { sessionID: "a" });
  await until(() => fake.spawned > before);
  fake.fail = false;
  await until(() => states().at(-1) === "idle");
  dispose();
});

await run(() => {
  for (const dispose of activeDisposers.splice(0)) dispose();
});
