import type { ServerRuntime, WorkerSample } from "@/api/types.gen";

export type Sample = Pick<ServerRuntime, "workers" | "sampled_at" | "uptime_seconds" | "mesh_started_ms">;
export const time = (sample: Sample) => Date.parse(sample.sampled_at);

export function appendSample(history: Sample[], next: Sample) {
  const prev = history.at(-1);
  if (
    !prev ||
    next.mesh_started_ms !== prev.mesh_started_ms ||
    next.uptime_seconds < prev.uptime_seconds ||
    next.workers?.some((w, i) => w.tick < (prev.workers?.[i]?.tick ?? 0))
  )
    return [next];
  if (time(next) <= time(prev)) return history;
  return [...history.filter((s) => time(next) - time(s) < 600000), next];
}

export function rate(history: Sample[], id: number, key: "transfers" | "rejected") {
  const a = history.at(-2),
    b = history.at(-1);
  if (!a || !b) return null;
  const start = a.workers?.[id],
    end = b.workers?.[id];
  const elapsed = time(b) - time(a);
  if (!start || !end || elapsed <= 0 || elapsed > 5000 || end[key] < start[key]) return null;
  return ((end[key] - start[key]) * 1000) / elapsed;
}
export function usage(w: WorkerSample) {
  return w.budget_ms ? Math.round((w.last_ms / w.budget_ms) * 100) : null;
}
