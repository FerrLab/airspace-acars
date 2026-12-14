package app

import (
	"errors"
	"testing"

	"airspace-acars/internal/domain"
)

// StartFlight refuses an aircraft that is not parked, and the refusal has to
// say of itself that it is expected: observability.Span.Fail reports anything
// else to Sentry, which is how a pilot taxiing at the moment auto-start fired
// became AIRSPACE-ACARS-P and -R.
func TestStartFlightRefusalsAreExpectedOutcomes(t *testing.T) {
	airborne := readyAt(sbgr)
	airborne.Sensors.OnGround = false
	rolling := readyAt(sbgr)
	rolling.Attitude.GS = 12

	cases := []struct {
		name string
		fd   *domain.FlightData
		want error
	}{
		{"airborne", airborne, errNotOnGround},
		{"rolling", rolling, errNotStationary},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := &routeAPI{}
			a, _, sim := newAutoApp(t, api)
			sim.set(tc.fd)

			err := a.StartFlight("AZU4512", "SBGR", "SBRJ", "42")

			if !errors.Is(err, tc.want) {
				t.Fatalf("StartFlight = %v, want %v", err, tc.want)
			}
			var expected interface{ Expected() bool }
			if !errors.As(err, &expected) || !expected.Expected() {
				t.Errorf("%q does not declare itself expected; it would be reported as a fault", err)
			}
			if n := api.count("POST /api/v2/acars/start"); n != 0 {
				t.Errorf("the flight was started %d times while %s", n, tc.name)
			}
			if got := a.GetFlightState(); got != "idle" {
				t.Errorf("flight state = %q, want idle", got)
			}
		})
	}
}

// A second start while a flight is open is the pilot double-clicking, not a
// defect; it is refused the same quiet way and the open flight is untouched.
func TestStartingAnActiveFlightIsRefusedAsExpected(t *testing.T) {
	api := &routeAPI{}
	a, _, sim := newAutoApp(t, api)
	sim.set(readyAt(sbgr))
	if err := a.StartFlight("AZU4512", "SBGR", "SBRJ", "42"); err != nil {
		t.Fatalf("first start: %v", err)
	}

	err := a.StartFlight("AZU4512", "SBGR", "SBRJ", "42")

	if !errors.Is(err, errFlightAlreadyActive) {
		t.Fatalf("second StartFlight = %v, want %v", err, errFlightAlreadyActive)
	}
	if n := api.count("POST /api/v2/acars/start"); n != 1 {
		t.Errorf("the server was asked to start %d flights, want 1", n)
	}
}

// A parked aircraft must still start: the refusals may not swallow the
// ordinary case.
func TestAParkedAircraftIsNotRefused(t *testing.T) {
	if err := startRefusalFor(readyAt(sbgr)); err != nil {
		t.Fatalf("a parked aircraft was refused: %v", err)
	}
}
