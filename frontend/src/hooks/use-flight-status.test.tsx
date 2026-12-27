import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { Events } from "@wailsio/runtime";
import { FlightService } from "../../bindings/airspace-acars";
import { useFlightStatus } from "./use-flight-status";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

type Handler = (event: { data: unknown }) => void;

function captureEvents() {
  const handlers: Handler[] = [];
  const off = vi.fn();
  vi.spyOn(Events, "On").mockImplementation(((_name: string, fn: Handler) => {
    handlers.push(fn);
    return off;
  }) as unknown as typeof Events.On);
  return { off, send: (data: unknown) => act(() => handlers[handlers.length - 1]({ data })) };
}

it("reads the status of a flight already under way, and follows its changes", async () => {
  const events = captureEvents();
  vi.spyOn(FlightService, "GetFlightStatus").mockResolvedValue({ phase: "taxi", events: [] });
  const { result, unmount } = renderHook(() => useFlightStatus("active"));
  await waitFor(() => expect(result.current.phase).toBe("taxi"));
  events.send({ phase: "airborne", events: [] });
  expect(result.current.phase).toBe("airborne");
  unmount();
  expect(events.off).toHaveBeenCalled();
});

it("does not let a slow read undo a newer event", async () => {
  const events = captureEvents();
  let answer: (s: { phase: string; events: [] }) => void = () => {};
  vi.spyOn(FlightService, "GetFlightStatus").mockImplementation((() =>
    new Promise((resolve) => { answer = resolve; })) as unknown as typeof FlightService.GetFlightStatus);
  const { result } = renderHook(() => useFlightStatus("active"));
  events.send({ phase: "airborne", events: [] });
  await act(async () => answer({ phase: "taxi", events: [] }));
  expect(result.current.phase).toBe("airborne");
});
