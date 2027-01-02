import { useState, useEffect } from "react";
import { useMesh, useMeshHealth } from "@/api/queries";
import type { MeshLayout, Server, ServerRuntime, WorkerSample } from "@/api/types.gen";
import { appendSample, continuous, rate, time, usage, type Sample } from "@/lib/mesh";
import { OpenInspectorButton } from "./inspector";
import { Badge } from "./ui/badge";

export function MeshBadge({ server }: { server: Server }) {
  const health = useMeshHealth(server);
  const count = health.data?.count;
  const stalled = health.data?.stalled?.length;
  if (health.isError) return count ? <Badge tone="warning">Health unknown</Badge> : null;
  if (stalled) return <Badge tone="danger">{stalled} stalled</Badge>;
  return count ? <Badge tone="success">{count} Workers</Badge> : null;
}

function MiniMap({ layout, rows }: { layout: MeshLayout; rows: WorkerSample[] }) {
  const points = layout.regions.flatMap((r) => r.polygon);
  const x = points.map((p) => p.x),
    y = points.map((p) => p.y);
  const left = Math.min(...x),
    top = Math.min(...y);
  const width = Math.max(...x) - left,
    height = Math.max(...y) - top;
  if (!width || !height || layout.regions.length !== rows.length) return null;
  return (
    <svg className="h-48 w-full rounded-md bg-muted" role="img" aria-label="Worker load by region" viewBox={[left, top, width, height].join(" ")}>
      {layout.regions.map((r) => {
        const w = rows[r.id],
          load = usage(w) ?? 0;
        const color = w.stalled ? "#dc2626" : load >= 100 ? "#ea580c" : load >= 75 ? "#d97706" : "#059669";
        return (
          <g key={r.id}>
            <polygon
              points={r.polygon.map((p) => p.x + "," + p.y).join(" ")}
              stroke={color}
              fill={color}
              vectorEffect="non-scaling-stroke"
              fillOpacity={w.stalled ? 0.48 : 0.19}
            />
            <text
              x={r.site.x}
              y={r.site.y}
              fontSize={Math.max(width / 36, height / 14)}
              textAnchor="middle"
              dominantBaseline="middle"
              fill="currentColor"
            >
              W{r.id}
            </text>
          </g>
        );
      })}
    </svg>
  );
}

const metrics = [
  ["last_ms", "Tick (ms)"],
  ["usage", "Budget (%)"],
  ["entities", "Entities"],
  ["sessions", "Sessions"],
  ["transfers", "Handoffs/s"],
  ["rejected", "Rejected/s"],
  ["pending", "Pending"],
  ["handoff_ms", "Last handoff (ms)"],
] as const;

function History({ history, id }: { history: Sample[]; id: number }) {
  const end = time(history[history.length - 1]);
  return (
    <div>
      <p className="my-2 text-xs text-muted-foreground">Last 10 minutes · Gaps indicate missing samples</p>
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
        {metrics.map(([key, label]) => {
          const values = history.map((s, i) => {
            const worker = s.workers?.[id];
            if (!worker) return null;
            if (key === "transfers" || key === "rejected") return rate(history.slice(Math.max(0, i - 1), i + 1), id, key);
            if (key === "usage") return usage(worker);
            if (key === "last_ms" && (!worker.tick || worker.stalled)) return null;
            return worker[key];
          });
          const points: { x: number; y: number }[] = [];
          const peak = Math.max(1, ...values.map((v) => v ?? 0));
          let path = "";
          values.forEach((v, i) => {
            if (v === null) return;
            const x = 200 - (end - time(history[i])) / 3000;
            const y = 39 - (36 * v) / peak;
            const gap = i === 0 || values[i - 1] === null || !continuous(history[i - 1], history[i]);
            if (gap && (values[i + 1] == null || !continuous(history[i], history[i + 1]))) points.push({ x, y });
            path += (gap ? "M" : "L") + x + " " + y + " ";
          });
          return (
            <div key={key} className="rounded border p-2 text-xs">
              {label} <strong>{values.at(-1)?.toFixed(1) ?? "—"}</strong>
              <svg viewBox="0 0 202 42" className="mt-1 h-12 w-full" preserveAspectRatio="none" aria-hidden="true">
                <path d="M0 39H202" stroke="currentColor" opacity=".2" />
                {points.map(({ x, y }) => <circle key={x} cx={x} cy={y} r={2} fill="currentColor" />)}
                <path d={path} fill="none" stroke="currentColor" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
              </svg>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function ServerMesh({ server, runtime, failedAt }: { server: Server; runtime: ServerRuntime; failedAt: number }) {
  const [expanded, setExpanded] = useState(false);
  const [selected, select] = useState<number | null>(null);
  const [history, setHistory] = useState<Sample[]>([runtime]);
  const [hidden, setHidden] = useState(false);
  const [lastFailure, setLastFailure] = useState(failedAt);
  useEffect(() => {
    const onVisibility = () => { if (document.hidden) setHidden(true); };
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);
  const previous = history[history.length - 1];
  if (previous.sampled_at !== runtime.sampled_at || previous.uptime_seconds > runtime.uptime_seconds) {
    setHistory(appendSample(history, { ...runtime, gap: hidden || failedAt !== lastFailure }));
    setHidden(false);
    setLastFailure(failedAt);
  }
  const layout = useMesh(server.id, runtime.mesh_started_ms ?? 0, expanded);
  const rows = runtime.workers ?? [];
  const stalled = rows.filter((w) => w.stalled);
  const healthy = rows.filter((w) => w.tick > 0 && !w.stalled);
  const measured = rows.every((w) => !!w.budget_ms);
  const rates = rows.map((w) => rate(history, w.id, "transfers"));
  const total = rates.every((v) => v !== null) ? rates.reduce((a, b) => a + b, 0).toFixed(1) : "—";
  const active = selected === null ? undefined : rows[selected];
  return (
    <details className="rounded-md border p-3 text-sm" onToggle={(e) => setExpanded(e.currentTarget.open)}>
      <summary className="cursor-pointer font-semibold">
        Server mesh · {healthy.length}/{rows.length} healthy
        {stalled.length > 0 && <span className="text-red-600"> · {stalled.map((w) => "W" + w.id).join(", ")} stalled</span>}
        {measured && (
          <span className="font-normal">
            {" "}
            · Peak load {healthy.length ? Math.max(...healthy.map((w) => usage(w) ?? 0)) + "%" : "—"} · {total} handoffs/s
          </span>
        )}
      </summary>
      {expanded && (
        <div className="mt-3 space-y-3">
          {layout.data && <MiniMap layout={layout.data} rows={rows} />}
          {layout.isError && <p>Region layout unavailable.</p>}
          <div className="overflow-x-auto">
            <table className="w-full whitespace-nowrap text-left text-xs tabular-nums">
              <thead>
                <tr>
                  {["Worker", "Health", "Tick age", "Entities", "Sessions", "Tick time", "Budget used", "Handoffs/s"].map((k) => (
                    <th className="p-2" key={k}>
                      {k}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {[...rows]
                  .sort((a, b) => Number(b.stalled) - Number(a.stalled))
                  .map((w) => (
                    <tr key={w.id} className="border-t">
                      <td>
                        <button
                          className="cursor-pointer p-2 font-semibold underline"
                          aria-expanded={selected === w.id}
                          onClick={() => select(w.id === selected ? null : w.id)}
                        >
                          W{w.id}
                        </button>
                      </td>
                      <td>
                        <Badge tone={w.stalled ? "danger" : "success"}>{w.stalled ? "Stalled" : w.tick ? "Healthy" : "Starting"}</Badge>
                      </td>
                      <td className="p-2">{Math.round(w.age_ms)} ms</td>
                      {[
                        measured ? w.entities : "—",
                        measured ? w.sessions : "—",
                        measured && w.tick && !w.stalled ? w.last_ms.toFixed(2) + " ms" : "—",
                        measured && w.tick && !w.stalled ? usage(w) + "%" : "—",
                        measured ? (rates[w.id]?.toFixed(1) ?? "—") : "—",
                      ].map((v, i) => (
                        <td key={i} className="p-2">
                          {v}
                        </td>
                      ))}
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>
          {active && (
            <section className="border-t pt-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <strong>
                  W{active.id} · Local tick {active.tick}
                </strong>
                {server.inspector && server.inspector_active && (
                  <OpenInspectorButton serverId={server.id} workerId={active.id} label="Open in Inspector" />
                )}
              </div>
              {measured && (
                <>
                  <p className="mt-2 text-xs">
                    {active.overruns} overruns · {active.transfers} handoffs · {active.rejected} rejected · {active.pending} pending
                  </p>
                  <History history={history} id={active.id} />
                </>
              )}
            </section>
          )}
        </div>
      )}
    </details>
  );
}
