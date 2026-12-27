import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { createInstance } from "i18next";
import { I18nextProvider } from "react-i18next";
import { FlightStatusPanel } from "./flight-status-panel";
import type { FlightData } from "@/hooks/use-flight-data";
import type { FlightStatus } from "@/lib/flight-status";
import en from "@/locales/en.json";

const i18n = createInstance();
await i18n.init({ lng: "en", resources: { en: { translation: en } }, keySeparator: false });
afterEach(cleanup);

const at = "2026-12-27T14:31:00Z";
const status: FlightStatus = {
  phase: "pushback",
  events: [
    { id: 4, at, kind: "engine_high_n1", value: 0, engine: 2 },
    { id: 3, at, kind: "flaps_set", value: 25, engine: 0 },
    { id: 2, at, kind: "pushback", value: 12400, engine: 0 },
    { id: 1, at, kind: "gate_departure", value: 0, engine: 0 },
  ],
};
const flightData = {
  weight: { totalWeight: 0, fuelWeight: 12399.6 },
  lights: { beacon: true, strobe: false, landing: false },
} as unknown as FlightData;

function view(overrides: Partial<Parameters<typeof FlightStatusPanel>[0]> = {}) {
  return (
    <I18nextProvider i18n={i18n}>
      <FlightStatusPanel connected finishing={false} status={status} flightData={flightData} {...overrides} />
    </I18nextProvider>
  );
}

it("says what the aircraft is doing, with the fuel and lights", () => {
  render(view());
  expect(screen.getByText(en["acars.status.phase.pushback"])).toBeInTheDocument();
  expect(screen.getByText("Fuel 12,400 lb")).toBeInTheDocument();
  const lights = within(screen.getByRole("list", { name: en["acars.status.lights"] })).getAllByRole("listitem");
  expect(lights.map((l) => l.textContent)).toEqual(["Beaconon", "Strobeoff", "Landingoff"]);
});

it("lists what changed, newest first, with the numbers filled in", () => {
  render(view());
  const rows = within(screen.getByRole("list", { name: en["acars.status.events"] })).getAllByRole("listitem");
  expect(rows.map((r) => r.querySelector("span")?.textContent)).toEqual([
    "Engine 2 high N1", "Flaps 25%", "Pushback started, fuel 12,400 lb", "Boarding started",
  ]);
});

it("keeps the history but not stale readings when the simulator is lost", () => {
  render(view({ connected: false }));
  expect(screen.getByText(en["acars.dashboard.connectionLost"])).toBeInTheDocument();
  expect(screen.queryByText(/^Fuel/)).not.toBeInTheDocument();
  expect(screen.queryByRole("list", { name: en["acars.status.lights"] })).not.toBeInTheDocument();
  expect(screen.getByRole("list", { name: en["acars.status.events"] })).toBeInTheDocument();
});
