package app

import (
	"testing"
	"time"

	"airspace-acars/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// statusFlight feeds a flightStatus a reading a second on a clock it owns.
type statusFlight struct {
	s    *flightStatus
	now  time.Time
	fd   domain.FlightData
	gsx  domain.GSXState
	sent []domain.FlightStatus
}

func newStatusFlight() *statusFlight {
	f := &statusFlight{now: flightStart}
	f.s = newFlightStatus(func(_ string, data interface{}) {
		f.sent = append(f.sent, *data.(*domain.FlightStatus))
	}, func() domain.GSXState { return f.gsx })
	f.s.now = func() time.Time { return f.now }
	f.fd.Sensors.OnGround = true
	f.s.Start(flightStart)
	return f
}

func (f *statusFlight) hold(d time.Duration) *statusFlight {
	for end := f.now.Add(d); f.now.Before(end); f.now = f.now.Add(time.Second) {
		f.s.Observe(&f.fd)
	}
	return f
}

// kinds lists the events in the order they happened.
func (f *statusFlight) kinds() []string {
	out := []string{}
	events := f.s.Snapshot().Events
	for i := len(events) - 1; i >= 0; i-- {
		out = append(out, events[i].Kind)
	}
	return out
}

// settledAtGate is a flight whose boarding event is already in the list, so
// a test only sees what it causes.
func settledAtGate(t *testing.T) *statusFlight {
	t.Helper()
	f := newStatusFlight().hold(5 * time.Second)
	require.Equal(t, []string{domain.PhaseBoarding}, f.kinds())
	return f
}

// The panel follows a flight from the gate to the gate without a speech pack.
func TestStatusFollowsAWholeFlight(t *testing.T) {
	f := settledAtGate(t)
	fly := func(alt, agl, vs, gs float64, d time.Duration) string {
		f.fd.Position.Altitude, f.fd.Position.AltitudeAGL = alt, agl
		f.fd.Attitude.VS, f.fd.Attitude.GS = vs, gs
		f.fd.Sensors.OnGround = agl <= 0
		f.hold(d)
		return f.s.Snapshot().Phase
	}
	f.fd.Weight.FuelWeight = 12_400.4
	assert.Equal(t, domain.PhasePushback, fly(0, 0, 0, 2, 5*time.Second))
	assert.Equal(t, 12_400, f.s.Snapshot().Events[0].Value, "pushback does not say the fuel on board")

	f.fd.Engines[0].Running = true
	assert.Equal(t, domain.PhaseTaxi, fly(0, 0, 0, 12, 5*time.Second))
	assert.Equal(t, domain.StatusAirborne, fly(500, 500, 2000, 160, 5*time.Second))
	assert.Equal(t, domain.PhaseClimbOut, fly(5_000, 5_000, 2000, 250, 70*time.Second))
	assert.Equal(t, domain.PhasePassing10000, fly(12_000, 12_000, 2000, 300, 5*time.Second))
	assert.Equal(t, domain.PhaseCruise, fly(36_000, 36_000, 0, 450, 3*time.Minute))
	assert.Equal(t, domain.PhaseDescend, fly(20_000, 20_000, -1500, 400, 20*time.Second))
	f.fd.Controls.GearDown = true
	assert.Equal(t, domain.PhaseFinalApproach, fly(1_000, 1_000, -700, 140, 5*time.Second))
	assert.Equal(t, domain.StatusLandingRoll, fly(0, 0, -180, 120, 5*time.Second))
	assert.Equal(t, domain.PhaseAfterLanding, fly(0, 0, 0, 10, 5*time.Second))
	assert.Equal(t, -700, f.s.Snapshot().Events[0].Value, "the landing does not carry its rate")
	f.fd.Engines[0].Running = false
	assert.Equal(t, domain.PhaseGateArrival, fly(0, 0, 0, 0, 5*time.Second))
}

func TestAFlashingLightIsNotAnEvent(t *testing.T) {
	f := settledAtGate(t)
	for range 30 {
		f.fd.Lights.Beacon = !f.fd.Lights.Beacon
		f.hold(2 * time.Second)
	}
	assert.Equal(t, []string{domain.PhaseBoarding}, f.kinds(), "a flashing beacon filled the list")
}

func TestSwitchesThatHoldAreEvents(t *testing.T) {
	cases := map[string]struct {
		set     func(fd *domain.FlightData, on bool)
		on, off string
	}{
		"beacon":    {func(fd *domain.FlightData, on bool) { fd.Lights.Beacon = on }, domain.EventBeaconOn, domain.EventBeaconOff},
		"strobe":    {func(fd *domain.FlightData, on bool) { fd.Lights.Strobe = on }, domain.EventStrobeOn, domain.EventStrobeOff},
		"landing":   {func(fd *domain.FlightData, on bool) { fd.Lights.Landing = on }, domain.EventLandingOn, domain.EventLandingOff},
		"autopilot": {func(fd *domain.FlightData, on bool) { fd.Autopilot.Master = on }, domain.EventAutopilotOn, domain.EventAutopilotOff},
		"apu":       {func(fd *domain.FlightData, on bool) { fd.APU.SwitchOn = on }, domain.EventAPUOn, domain.EventAPUOff},
		"gear":      {func(fd *domain.FlightData, on bool) { fd.Controls.GearDown = on }, domain.EventGearDown, domain.EventGearUp},
		"seatbelt":  {func(fd *domain.FlightData, on bool) { fd.Cabin.SeatbeltSign = on }, domain.EventSeatbeltOn, domain.EventSeatbeltOff},
		"spoilers": {func(fd *domain.FlightData, on bool) {
			fd.Controls.Spoilers = 0
			if on {
				fd.Controls.Spoilers = 100
			}
		}, domain.EventSpoilersOut, domain.EventSpoilersIn},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newStatusFlight()
			f.fd.Cabin.SeatbeltKnown = true
			f.hold(5 * time.Second)
			c.set(&f.fd, true)
			f.hold(5 * time.Second)
			c.set(&f.fd, false)
			f.hold(5 * time.Second)
			assert.Equal(t, []string{domain.PhaseBoarding, c.on, c.off}, f.kinds())
		})
	}
}

// An aircraft whose seatbelt sign nobody reads must not report it off.
func TestAnUnreadSeatbeltSignIsNotAnEvent(t *testing.T) {
	f := settledAtGate(t)
	f.fd.Cabin.SeatbeltSign = true
	f.hold(10 * time.Second)
	assert.Equal(t, []string{domain.PhaseBoarding}, f.kinds())
}

func TestFlapsReportOnlyWhereTheyStop(t *testing.T) {
	f := settledAtGate(t)
	for _, pct := range []float64{5, 10, 15, 20, 25} {
		f.fd.Controls.Flaps = pct
		f.hold(time.Second)
	}
	f.hold(5 * time.Second)
	assert.Equal(t, []string{domain.PhaseBoarding, domain.EventFlapsSet}, f.kinds())
	assert.Equal(t, 25, f.s.Snapshot().Events[0].Value)
	f.fd.Controls.Flaps = 0
	f.hold(5 * time.Second)
	assert.Equal(t, domain.EventFlapsUp, f.s.Snapshot().Events[0].Kind)
}

func TestEngineThrustCrossesFiftyPercentOnce(t *testing.T) {
	f := settledAtGate(t)
	n1 := func(v float64) {
		f.fd.Engines[1].N1 = v
		f.hold(5 * time.Second)
	}
	n1(20)
	n1(85)
	for range 5 { // an approach flown around 50%
		n1(47)
		n1(52)
	}
	n1(30)
	assert.Equal(t, []string{domain.PhaseBoarding, domain.EventEngineHighN1, domain.EventEngineLowN1}, f.kinds())
	assert.Equal(t, 2, f.s.Snapshot().Events[0].Engine, "the event names the wrong engine")
}

func TestABounceIsNotATakeoff(t *testing.T) {
	f := settledAtGate(t)
	f.fd.Sensors.OnGround = false
	f.hold(2 * time.Second)
	f.fd.Sensors.OnGround = true
	f.hold(5 * time.Second)
	assert.NotContains(t, f.kinds(), domain.StatusAirborne)
}

// With GSX answering, boarding waits for GSX, and the panel says so.
func TestStatusWaitsForGSXBoarding(t *testing.T) {
	f := newStatusFlight()
	f.gsx.Connected = true
	f.hold(5 * time.Second)
	assert.Equal(t, domain.StatusPreparing, f.s.Snapshot().Phase)
	f.gsx.Boarding.State = domain.GSXActive
	f.hold(time.Second)
	assert.Equal(t, domain.PhaseBoarding, f.s.Snapshot().Phase)
}

func TestStatusIsSentOnlyWhenItChanges(t *testing.T) {
	f := settledAtGate(t)
	before := len(f.sent)
	f.hold(time.Minute)
	assert.Len(t, f.sent, before, "an idle aircraft is sent every second")
	f.fd.Lights.Beacon = true
	f.hold(10 * time.Second)
	require.Len(t, f.sent, before+1)
	assert.Equal(t, domain.EventBeaconOn, f.sent[before].Events[0].Kind)
}

func TestStatusKeepsTheNewestEvents(t *testing.T) {
	f := settledAtGate(t)
	for range statusEventsMax + 5 {
		f.fd.Lights.Landing = !f.fd.Lights.Landing
		f.hold(5 * time.Second)
	}
	events := f.s.Snapshot().Events
	require.Len(t, events, statusEventsMax)
	assert.Equal(t, statusEventsMax+6, events[0].ID, "the newest event was dropped")
}

func TestStatusForgetsTheFlightThatEnded(t *testing.T) {
	f := settledAtGate(t)
	f.s.Stop()
	f.hold(10 * time.Second)
	assert.Empty(t, f.s.Snapshot().Phase)
	assert.Empty(t, f.s.Snapshot().Events)
}

// A flight without a booking has no speech pack, and still has a status.
func TestAppFollowsTheStatusOfAFlightWithoutABooking(t *testing.T) {
	a, _, sim := newAutoApp(t, &routeAPI{})
	a.status = newFlightStatus(func(string, interface{}) {}, func() domain.GSXState { return domain.GSXState{} })
	sim.set(atTheGate())

	require.NoError(t, a.StartFlight("AZU4512", "SBGR", "SBRJ", ""))
	assert.Equal(t, domain.StatusPreparing, a.GetFlightStatus().Phase)
	require.NoError(t, a.StopFlight())
	assert.Empty(t, a.GetFlightStatus().Phase, "the ended flight is still on the panel")
}
