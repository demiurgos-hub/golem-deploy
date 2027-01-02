import { expect, it } from "vitest";
import { appendSample, rate, type Sample } from "./mesh";

function sample(t: number, transfers: number): Sample {
  return {
    sampled_at: new Date(t * 1000).toISOString(),
    uptime_seconds: t,
    workers: [
      {
        id: 0,
        tick: t,
        age_ms: 1,
        stalled: false,
        entities: 10,
        sessions: 1,
        last_ms: 3,
        budget_ms: 50,
        overruns: 0,
        transfers,
        rejected: 0,
        pending: 1,
        handoff_ms: 4,
      },
    ],
  };
}

it("calculates rates only across consecutive samples of the same process", () => {
  const a = sample(1, 2),
    b = sample(4, 8);
  expect(rate([a, b], 0, "transfers")).toBe(2);
  expect(rate([b, sample(12, 9)], 0, "transfers")).toBeNull();
  expect(rate([b, sample(7, 1)], 0, "transfers")).toBeNull();
  expect(appendSample([a, b], { ...sample(5, 2), mesh_started_ms: 42 })).toHaveLength(1);
  expect(appendSample([a, b], sample(602, 4))).toHaveLength(2);
});
