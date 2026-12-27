import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { FlightService } from "../../bindings/airspace-acars";
import { EMPTY_FLIGHT_STATUS, type FlightStatus } from "@/lib/flight-status";

/**
 * The flight's phase and recent events. The backend sends "flight-status"
 * only when something changes, so the status is also read on mount and when
 * the flight starts or ends.
 */
export function useFlightStatus(flightState: "idle" | "active" | "finishing"): FlightStatus {
  const [status, setStatus] = useState<FlightStatus>(EMPTY_FLIGHT_STATUS);
  useEffect(() => {
    let cancelled = false;
    // An event is always newer than the read that was under way when it came.
    let received = false;
    const off = Events.On("flight-status", (event: { data: FlightStatus | null }) => {
      if (cancelled || !event?.data) return;
      received = true;
      setStatus(event.data);
    });
    Promise.resolve(FlightService.GetFlightStatus())
      .then((s) => {
        if (!cancelled && !received && s) setStatus(s as unknown as FlightStatus);
      })
      // The next change arrives as an event.
      .catch(() => {});
    return () => {
      cancelled = true;
      off();
    };
  }, [flightState]);
  return status;
}
