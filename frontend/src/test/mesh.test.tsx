import { expect, it } from "vitest";
import { screen, within } from "@testing-library/react";
import { account, jsonResponse, streamResponse } from "@/test/fake-api";
import { buildFixture, inspectorOff, projectFixture, runtimeFixture, serverFixture } from "@/test/fixtures";
import { renderApp } from "@/test/render-app";

it("loads the layout on expansion, shows the stalled Worker first and opens its history", async () => {
  const workers = [0, 1].map((id) => ({
    id,
    tick: 310 - id,
    stalled: id === 1,
    age_ms: id ? 12000 : 12,
    entities: 8,
    sessions: 3,
    transfers: 21,
    rejected: 0,
    pending: 2,
    handoff_ms: 3,
    last_ms: 15,
    budget_ms: 50,
    overruns: 1,
  }));
  const regions = workers.map(({ id }) => ({
    id,
    site: { x: id, y: 0 },
    polygon: [
      { x: id - 1, y: -1 },
      { x: id + 1, y: -1 },
      { x: id, y: 1 },
    ],
  }));
  let requests = 0;
  const { user } = renderApp({
    path: "/servers/3",
    signedInAs: account({ id: 2, role: "developer", username: "dev" }),
    routes: {
      "GET /servers/{id}": () => jsonResponse(200, serverFixture({ state: "running" })),
      "GET /projects": () => jsonResponse(200, { items: [projectFixture()] }),
      "GET /jobs": () => jsonResponse(200, { items: [] }),
      "GET /builds": () => jsonResponse(200, { items: [buildFixture()] }),
      "GET /inspector": () => jsonResponse(200, inspectorOff()),
      "GET /servers/{id}/logs": () => streamResponse().response,
      "GET /servers/{id}/runtime": () =>
        jsonResponse(200, runtimeFixture({ workers, mesh_started_ms: 1, ready: false, not_ready_reason: "worker_stalled" })),
      "GET /servers/{id}/mesh": () => {
        requests++;
        return jsonResponse(200, { regions });
      },
    },
  });
  const summary = await screen.findByText(/Server mesh/);
  expect(requests).toBe(0);
  expect(summary).toHaveTextContent("1/2 healthy");
  await user.click(summary);
  expect(await screen.findByRole("img", { name: "Worker load by region" })).toBeInTheDocument();
  const panel = within(summary.parentElement!);
  const buttons = panel.getAllByRole("button", { name: /^W[01]$/ });
  expect(buttons[0]).toHaveTextContent("W1");
  await user.click(buttons[0]);
  expect(panel.getByText(/Local tick 309/)).toBeInTheDocument();
  expect(panel.getByText(/Last 10 minutes/)).toBeInTheDocument();
  expect(panel.getByText(/Budget \(%\)/)).toHaveTextContent("—");
  expect(panel.getByText(/Tick \(ms\)/)).toHaveTextContent("—");
  expect(summary.parentElement!.querySelector("svg circle")).toBeInTheDocument();
  await user.click(summary);
  await user.click(summary);
  expect(requests).toBe(1);
});
