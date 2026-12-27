# Live flight status: what the aircraft is doing, and what just changed

Status: approved. Issue: FerrLab/airspace-acars#152.

## Goal

While a flight was tracked, the Flight tracking card only said "Tracking
active". Pilots asked to see the flight move: boarding, pushing back with the
fuel on board, taxiing, lights, flaps, gear, engines. The card now shows the
current phase with the fuel and exterior lights, and a list of what changed,
newest first.

## Approaches considered

- **Only the current state.** Smaller, nothing to keep. Rejected: a change
  between two glances is lost, and the change is what makes it feel alive.
- **Read the flight attendant's phases.** They are already detected, but the
  attendant drops its detector when the airline has no speech pack or the
  flight has no booking, and those pilots would see nothing.
- **Derive it in the webview.** The list would be lost when the pilot changes
  tab or reloads, and the phase rules would exist twice.
- **Chosen: a tracker of its own in the backend**, holding a second instance
  of the attendant's `phaseDetector`, which is pure and needs no pack.

## Design

- `flightStatus` (`internal/app/flight_status.go`) owns its state and lock.
  `App` starts it with the flight, stops it when the flight ends, and feeds it
  every reading the attendant gets: the data stream and the flare sampler.
- It returns `domain.FlightStatus`: the phase and the last 30 events. An event
  is a kind with a number or an engine; the webview words it.
- The `flight-status` event goes out only when something changed.
  `FlightService.GetFlightStatus` gives a webview that just loaded the rest.
- Fuel and lights "now" come from `flight-data`, which the webview has.

### Filtering

- Every switch, lever and engine must hold a new value for three seconds
  before it is an event. A flashing light never does, and flaps on the move
  only report where they stop.
- N1 is high from 50% and low again under 45%, so an approach flown around
  50% does not fill the list.
- The first reading is the baseline and is not an event.

## Span points

None: it does no I/O and runs once a second. `flight.status_event` counts the
events by kind.

## Out of scope

- The parking brake, which neither adapter reads.
- Sending the events to the airline, or keeping them after the flight.

## Screenshot

Sample data, not a real flight.

![The tracking card while taxiing](../images/live-flight-status-en.jpg)
