import type { ServerRuntime, WorkerSample } from "@/api/types.gen";

export type Sample = Pick<ServerRuntime, "workers" | "sampled_at" | "uptime_seconds" | "mesh_started_ms"> & { gap?: boolean };

/** A slow response can still be consecutive. Explicit failures and hidden tabs break the series. */
export function continuous(a: Sample | undefined, b: Sample) {
  return !!a && !b.gap && time(b) > time(a) && time(b) - time(a) <= 6000;
}
export const time = (sample: Sample) => Date.parse(sample.sampled_at);

export function appendSample(history: Sample[], next: Sample) {
  const prev = history.at(-1);
  if (
    !prev ||
    time(next) < time(prev) ||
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
  if (!start || !end || !continuous(a, b) || start.stalled || end.stalled || !start.tick || !end.tick || end[key] < start[key]) return null;
  return ((end[key] - start[key]) * 1000) / elapsed;
}
export function usage(w: WorkerSample) {
  return w.tick && !w.stalled && w.budget_ms ? Math.round((w.last_ms / w.budget_ms) * 100) : null;
}

export function loadColor(worker: WorkerSample) {
  const load = usage(worker);
  if (worker.stalled) return "#dc2626";
  if (load === null) return "#94a3b8";
  return load >= 100 ? "#ea580c" : load >= 75 ? "#d97706" : "#059669";
}
