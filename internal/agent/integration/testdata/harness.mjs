import { isDeepStrictEqual } from "node:util";
import { fake } from "./fakeqcrew.mjs";

const tests = [];
export const test = (name, run) => tests.push({ name, run });

export function expect(got) {
  const check = (ok, what, want) => {
    if (!ok) throw new Error(`${JSON.stringify(got)} ${what} ${JSON.stringify(want)}`);
  };
  return {
    toBe: (want) => check(Object.is(got, want), "is not", want),
    toEqual: (want) => check(isDeepStrictEqual(got, want), "does not equal", want),
    toContain: (want) => check(got.includes(want), "does not contain", want),
    toHaveLength: (want) => check(got.length === want, "has not the length", want),
    not: { toContain: (want) => check(!got.includes(want), "contains", want) },
  };
}

// until waits for a condition, never for a fixed time.
export async function until(condition, what = String(condition)) {
  const deadline = Date.now() + 15_000;
  while (!condition()) {
    if (Date.now() > deadline) throw new Error(`never: ${what}`);
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
}

export async function run(cleanup) {
  process.env.QCREW_PANE_ID = "p";
  process.env.QCREW_SESSION = "s";
  let failed = 0;
  for (const { name, run } of tests) {
    Object.assign(fake, { hold: false, fail: false, hang: false, spawned: 0 });
    fake.reports.length = 0;
    fake.held.length = 0;
    try {
      await run();
      const numbers = fake.reports.map((r) => r.seq);
      if (numbers.some((n, i) => i && n <= numbers[i - 1])) throw new Error(`numbers ${numbers}`);
    } catch (err) {
      failed++;
      console.error(`${name}: ${err.stack}`);
    }
    fake.hold = false;
    fake.hang = false;
    fake.fail = false;
    for (const held of fake.held.splice(0)) held();
    cleanup?.();
    await until(() => fake.running === 0, `${name}: reports still run`);
  }
  process.exit(failed ? 1 : 0);
}
