package app

import (
	"sync"
	"time"

	"airspace-acars/internal/domain"
	"airspace-acars/observability"
)

// flightStatusEvent carries a fresh domain.FlightStatus after the phase or
// the event list changed. Consumed by use-flight-status.ts.
const flightStatusEvent = "flight-status"

const (
	// statusSettle is how long a switch, lever or engine has to hold a new
	// value before it is an event. Lights read from some add-ons flash with
	// the lamp and flaps report every step on their way; three seconds
	// outlasts both and still feels immediate on the panel.
	statusSettle = 3 * time.Second
	// statusEventsMax is how many events are kept. A flight has around forty
	// and the panel shows a handful, so thirty is a good scroll back.
	statusEventsMax = 30
	// highN1 and lowN1 bound an engine's thrust as high or low. They are
	// apart so an approach flown around 50% does not report every nudge.
	highN1 = 50.0
	lowN1  = 45.0
	// spoilersOutPct is the lever position that counts as extended. An armed
	// lever sits just off its stop on some aircraft.
	spoilersOutPct = 10.0
)

// settled follows a reading and tells when it has changed for good: a new
// value counts once it has held for statusSettle.
type settled[T comparable] struct {
	known      bool
	value, raw T
	since      time.Time // when raw was first read
}

// step takes a reading and reports whether value has just changed. The first
// reading is the baseline, not a change.
func (s *settled[T]) step(v T, at time.Time) bool {
	if !s.known {
		s.known, s.value, s.raw, s.since = true, v, v, at
		return false
	}
	if v != s.raw {
		s.raw, s.since = v, at
	}
	if s.raw == s.value || at.Sub(s.since) < statusSettle {
		return false
	}
	s.value = s.raw
	return true
}

// engineStatus is what is followed of one engine.
type engineStatus struct {
	running settled[bool]
	high    settled[bool]
}

// statusReadings are the aircraft's settled readings for one flight.
type statusReadings struct {
	beacon, strobe, landing  settled[bool]
	seatbelt, autopilot, apu settled[bool]
	gear, spoilers, onGround settled[bool]
	flaps                    settled[int]
	engines                  [4]engineStatus
}

// flightStatus keeps what the tracking panel shows: the flight's phase and
// what has changed on the aircraft. It runs its own phaseDetector because the
// flight attendant drops hers when the airline has no speech pack or the
// flight has no booking, and the panel is for those pilots too.
type flightStatus struct {
	emit func(name string, data interface{})
	gsx  func() domain.GSXState
	now  func() time.Time

	// mu guards every field below. Nothing is emitted while it is held.
	mu       sync.Mutex
	detector *phaseDetector // nil while no flight is tracked
	readings statusReadings
	phase    string
	events   []domain.StatusEvent // oldest first
	lastID   int
	changed  bool // something the webview has not been sent
}

func newFlightStatus(emit func(string, interface{}), gsx func() domain.GSXState) *flightStatus {
	return &flightStatus{emit: emit, gsx: gsx, now: time.Now}
}

// Start begins following a flight, forgetting the one before. A nil
// flightStatus (an App built without NewApp, in tests) does nothing.
func (s *flightStatus) Start(start time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detector = newPhaseDetector(phaseConfig{start: start, landing: domain.DefaultLandingThresholds})
	s.readings = statusReadings{}
	s.phase, s.events, s.lastID = domain.StatusPreparing, nil, 0
	s.changed = true
}

// Stop ends the flight. It emits nothing, since it is called with the flight
// lock held; the webview reads the status again when the flight state changes.
func (s *flightStatus) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detector, s.phase, s.events = nil, "", nil
	s.changed = false
}

// Snapshot is the status as the panel shows it, newest event first.
func (s *flightStatus) Snapshot() domain.FlightStatus {
	if s == nil {
		return domain.FlightStatus{Events: []domain.StatusEvent{}}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// snapshotLocked copies the status. Callers hold s.mu.
func (s *flightStatus) snapshotLocked() domain.FlightStatus {
	snap := domain.FlightStatus{Phase: s.phase, Events: make([]domain.StatusEvent, 0, len(s.events))}
	for i := len(s.events) - 1; i >= 0; i-- {
		snap.Events = append(snap.Events, s.events[i])
	}
	return snap
}

// Observe takes one reading of the aircraft, from the data stream or the
// flare sampler, and tells the webview if it changed anything.
func (s *flightStatus) Observe(fd *domain.FlightData) {
	if s == nil || fd == nil {
		return
	}
	gsx := s.gsx()

	s.mu.Lock()
	if s.detector == nil {
		s.mu.Unlock()
		return
	}
	now := s.now()
	s.groundLocked(fd, now)
	s.phasesLocked(phaseSample{at: now, fd: fd, gsx: gsx})
	s.switchesLocked(fd, now)
	s.enginesLocked(fd, now)
	changed := s.changed
	s.changed = false
	snap := s.snapshotLocked()
	s.mu.Unlock()

	if changed {
		s.emit(flightStatusEvent, &snap)
	}
}

// groundLocked follows lift-off and touchdown, which the cabin's phases do
// not have. A bounce does not settle, so it is neither. Callers hold s.mu.
func (s *flightStatus) groundLocked(fd *domain.FlightData, at time.Time) {
	first := !s.readings.onGround.known
	settledNow := s.readings.onGround.step(fd.Sensors.OnGround, at)
	switch {
	case first && !fd.Sensors.OnGround:
		s.setPhaseLocked(domain.StatusAirborne)
	case !settledNow:
	case !s.readings.onGround.value:
		s.setPhaseLocked(domain.StatusAirborne)
		s.addLocked(domain.StatusEvent{Kind: domain.StatusAirborne}, at)
	case fd.Attitude.GS >= rolloutEndKt:
		s.setPhaseLocked(domain.StatusLandingRoll)
	}
}

// phasesLocked runs the phase detector. Callers hold s.mu.
func (s *flightStatus) phasesLocked(sample phaseSample) {
	for _, f := range s.detector.step(sample) {
		// The detector only reports the seatbelt sign in flight, for the
		// announcements; switchesLocked follows it from the gate.
		if f.phase == domain.PhaseSeatbeltOn || f.phase == domain.PhaseSeatbeltOff {
			continue
		}
		e := domain.StatusEvent{Kind: f.phase}
		switch f.phase {
		case domain.PhasePushback:
			e.Value = round(sample.fd.Weight.FuelWeight)
		case domain.PhaseAfterLanding:
			e.Value = f.reason.VS
		}
		s.setPhaseLocked(f.phase)
		s.addLocked(e, sample.at)
	}
}

// switchesLocked follows the lights, switches and levers. Callers hold s.mu.
func (s *flightStatus) switchesLocked(fd *domain.FlightData, at time.Time) {
	r := &s.readings
	toggle := func(t *settled[bool], v bool, on, off string) {
		if !t.step(v, at) {
			return
		}
		kind := off
		if t.value {
			kind = on
		}
		s.addLocked(domain.StatusEvent{Kind: kind}, at)
	}
	toggle(&r.beacon, fd.Lights.Beacon, domain.EventBeaconOn, domain.EventBeaconOff)
	toggle(&r.strobe, fd.Lights.Strobe, domain.EventStrobeOn, domain.EventStrobeOff)
	toggle(&r.landing, fd.Lights.Landing, domain.EventLandingOn, domain.EventLandingOff)
	toggle(&r.autopilot, fd.Autopilot.Master, domain.EventAutopilotOn, domain.EventAutopilotOff)
	toggle(&r.apu, fd.APU.SwitchOn, domain.EventAPUOn, domain.EventAPUOff)
	toggle(&r.gear, fd.Controls.GearDown, domain.EventGearDown, domain.EventGearUp)
	toggle(&r.spoilers, fd.Controls.Spoilers > spoilersOutPct, domain.EventSpoilersOut, domain.EventSpoilersIn)
	if fd.Cabin.SeatbeltKnown {
		toggle(&r.seatbelt, fd.Cabin.SeatbeltSign, domain.EventSeatbeltOn, domain.EventSeatbeltOff)
	}
	if r.flaps.step(round(fd.Controls.Flaps), at) {
		e := domain.StatusEvent{Kind: domain.EventFlapsSet, Value: r.flaps.value}
		if r.flaps.value <= 0 {
			e = domain.StatusEvent{Kind: domain.EventFlapsUp}
		}
		s.addLocked(e, at)
	}
}

// enginesLocked follows each engine's start, stop and thrust. Callers hold
// s.mu.
func (s *flightStatus) enginesLocked(fd *domain.FlightData, at time.Time) {
	for i, e := range fd.Engines {
		eng := &s.readings.engines[i]
		if eng.running.step(e.Running, at) {
			kind := domain.EventEngineStopped
			if eng.running.value {
				kind = domain.EventEngineStarted
			}
			s.addLocked(domain.StatusEvent{Kind: kind, Engine: i + 1}, at)
		}
		// Between the two bounds the engine keeps the state it settled in.
		high := e.N1 >= highN1 || (eng.high.value && e.N1 >= lowN1)
		if eng.high.step(high, at) {
			kind := domain.EventEngineLowN1
			if eng.high.value {
				kind = domain.EventEngineHighN1
			}
			s.addLocked(domain.StatusEvent{Kind: kind, Engine: i + 1}, at)
		}
	}
}

// setPhaseLocked changes the phase shown. Callers hold s.mu.
func (s *flightStatus) setPhaseLocked(phase string) {
	if s.phase != phase {
		s.phase, s.changed = phase, true
	}
}

// addLocked appends an event, dropping the oldest past statusEventsMax.
// Callers hold s.mu.
func (s *flightStatus) addLocked(e domain.StatusEvent, at time.Time) {
	s.lastID++
	e.ID, e.At = s.lastID, at
	s.events = append(s.events, e)
	if len(s.events) > statusEventsMax {
		s.events = s.events[len(s.events)-statusEventsMax:]
	}
	s.changed = true
	observability.Count("flight.status_event", "kind", e.Kind)
}

// GetFlightStatus is the phase and recent events of the flight under way.
func (a *App) GetFlightStatus() domain.FlightStatus { return a.status.Snapshot() }
