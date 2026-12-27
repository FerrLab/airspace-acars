// The tracking panel's view of FlightService.GetFlightStatus, typed here as
// attendant.ts types the attendant's snapshot, so tests need no generated
// bindings. Field names follow internal/domain/flight_status.go.

export interface StatusEvent {
  id: number;
  at: string;
  /** A flight phase, or one of the Event* kinds. */
  kind: string;
  value: number;
  /** The engine's number from 1, 0 for events of no engine. */
  engine: number;
}

export interface FlightStatus {
  phase: string;
  /** Newest first. */
  events: StatusEvent[] | null;
}

export const EMPTY_FLIGHT_STATUS: FlightStatus = { phase: "", events: [] };

/** The translation key for the phase the panel shows. */
export function statusPhaseKey(phase: string): string {
  return `acars.status.phase.${phase || "preparing"}`;
}

/** The translation key and values for an event. */
export function statusEventText(event: StatusEvent, locale: string): [string, { value: string; engine: number }] {
  return [`acars.status.event.${event.kind}`, { value: event.value.toLocaleString(locale), engine: event.engine }];
}
