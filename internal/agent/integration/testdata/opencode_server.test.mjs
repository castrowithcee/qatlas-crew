// Cases adapted from herdr (src/integration/assets/opencode and kilo,
// Apache-2.0, see THIRD_PARTY_NOTICES.md).
import { fake, release } from "./fakeqcrew.mjs";
import { expect, run, test, until } from "./harness.mjs";

let copy = 0;
const load = async (file = "opencode.mjs") => (await import(`./${file}?test=${++copy}`)).QcrewAgentStatePlugin();
const states = () => fake.reports.map((r) => r.state);
const sessions = () => fake.reports.map((r) => r.session);
const event = (plugin, type, properties) => plugin.event({ event: { type, properties } });

test("serializes lifecycle reports", async () => {
  process.argv = ["bun", "index.js", "run"];
  const plugin = await load();
  fake.hold = true;
  const working = event(plugin, "session.status", { sessionID: "root", status: { type: "busy" } });
  const idle = event(plugin, "session.status", { sessionID: "root", status: { type: "idle" } });
  expect(fake.spawned).toBe(1);
  release();
  await Promise.all([working, idle]);
  expect(states()).toEqual(["working", "idle"]);
});

test("suppresses redundant same-session updates", async () => {
  const plugin = await load();
  await event(plugin, "session.status", { sessionID: "root", status: { type: "busy" } });
  await event(plugin, "session.updated", { sessionID: "root" });
  await event(plugin, "session.updated", { sessionID: "next" });
  expect(states()).toEqual(["working", undefined]);
  expect(sessions()).toEqual(["root", "next"]);
  expect(fake.reports[1].start).toBe(undefined);
});

test("does not take activity of another root or a global creation for a selection", async () => {
  const plugin = await load();
  await plugin["chat.message"]({ sessionID: "visible" });
  await plugin["chat.message"]({ sessionID: "attached" });
  await event(plugin, "session.created", { sessionID: "created" });
  await event(plugin, "session.updated", { sessionID: "created" });
  expect(sessions()).toEqual(["visible", "attached"]);
  expect(states()).toEqual(["working", "working"]);
});

test("reports statuses and the other events", async () => {
  const plugin = await load();
  for (const [type, status] of [["session.status", { type: "retry" }], ["session.error"], ["session.idle"],
    ["session.compacted"], ["permission.asked"], ["tool.execute.after"], ["session.deleted"]]) {
    await event(plugin, type, { sessionID: "root", status });
  }
  expect(states()).toEqual(["working", "blocked", "idle", "working", "blocked", "working"]);
});

test("reports child prompts on the root, not as a new session", async () => {
  const plugin = await load();
  await event(plugin, "session.created", { info: { id: "child", parentID: "root" } });
  await event(plugin, "session.created", { info: { id: "nested", parentID: "child" } });
  await plugin["chat.message"]({ sessionID: "other" });
  for (const type of ["permission.asked", "question.asked", "permission.replied", "question.replied",
    "question.rejected", "session.idle"]) {
    await event(plugin, type, { sessionID: "nested" });
  }
  await plugin["chat.message"]({ sessionID: "nested" });
  expect(states()).toEqual(["working", "blocked", "blocked", "working", "working", "working"]);
  expect(sessions()).toEqual(["other", "root", "root", "root", "root", "root"]);
});

test("only local run and Mini own the lifecycle", async () => {
  for (const args of [["run"], ["run", "--session", "x"], ["--mini"], ["--mini", "--session", "x"],
    ["--print-logs", "--log-level", "DEBUG", "run"], ["run", "--", "--attach"]]) {
    process.argv = ["bun", "index.js", ...args];
    expect(typeof (await load()).event).toBe("function");
  }
  for (const args of [[], ["--session", "x"], ["serve"], ["web"], ["attach", "http://localhost:4096"],
    ["run", "--attach", "http://localhost:4096"], ["--mini", "--attach=http://localhost:4096"],
    ["serve", "--", "--mini"]]) {
    process.argv = ["bun", "index.js", ...args];
    expect(await load()).toEqual({});
  }
  process.argv = ["bun", "cli/tui/worker.js"];
  expect(await load()).toEqual({});
  expect(fake.spawned).toBe(0);
});

test("keeps the V1 hooks in the entry of both versions", async () => {
  process.argv = ["bun", "index.js", "run"];
  const module = await import(`./opencode.mjs?test=${++copy}`);
  expect(module.default.server).toBe(module.QcrewAgentStatePlugin);
  expect(await module.default.setup({})).toBe(undefined);
  expect(fake.spawned).toBe(0);
});

test("is silent outside a pane", async () => {
  delete process.env.QCREW_PANE_ID;
  expect(await load()).toEqual({});
  expect(await load("kilo.mjs")).toEqual({});
  process.env.QCREW_PANE_ID = "p";
});

test("Kilo reports sessions with their start, and states", async () => {
  const plugin = await load("kilo.mjs");
  await event(plugin, "session.created", { sessionID: "a" });
  await plugin["chat.message"]({ sessionID: "a" });
  await event(plugin, "session.status", { sessionID: "a", status: "running" });
  await event(plugin, "session.status", { sessionID: "a", status: "other" });
  for (const type of ["permission.asked", "question.replied", "session.idle", "session.deleted"]) {
    await event(plugin, type, { sessionID: "a" });
  }
  expect(fake.reports.map((r) => r.agent)).toEqual(Array(7).fill("kilo"));
  expect(fake.reports.map((r) => r.start)).toEqual(["startup", undefined, undefined, "startup",
    undefined, undefined, undefined]);
  expect(states()).toEqual([undefined, "working", "working", undefined, "blocked", "working", "idle"]);
});

await run();
