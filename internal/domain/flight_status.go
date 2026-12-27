package domain

import "time"

// Phases the tracking panel shows besides the flight attendant's Phase*
// values: the stretches of a flight in which the cabin hears nothing.
const (
	// StatusPreparing is a flight at the gate before boarding has begun.
	StatusPreparing = "preparing"
	// StatusAirborne is from lift-off until the climb-out.
	StatusAirborne = "airborne"
	// StatusLandingRoll is from touchdown until the aircraft has slowed.
	StatusLandingRoll = "landing_roll"
)

// Kinds of StatusEvent besides the phases, which use the phase's own id.
const (
	EventBeaconOn      = "beacon_on"
	EventBeaconOff     = "beacon_off"
	EventStrobeOn      = "strobe_on"
	EventStrobeOff     = "strobe_off"
	EventLandingOn     = "landing_lights_on"
	EventLandingOff    = "landing_lights_off"
	EventSeatbeltOn    = "seatbelt_on"
	EventSeatbeltOff   = "seatbelt_off"
	EventAutopilotOn   = "autopilot_on"
	EventAutopilotOff  = "autopilot_off"
	EventAPUOn         = "apu_on"
	EventAPUOff        = "apu_off"
	EventGearDown      = "gear_down"
	EventGearUp        = "gear_up"
	EventSpoilersOut   = "spoilers_extended"
	EventSpoilersIn    = "spoilers_retracted"
	EventFlapsSet      = "flaps_set" // Value is the lever, percent
	EventFlapsUp       = "flaps_up"
	EventEngineStarted = "engine_started" // Engine is set
	EventEngineStopped = "engine_stopped" // Engine is set
	EventEngineHighN1  = "engine_high_n1" // Engine is set
	EventEngineLowN1   = "engine_low_n1"  // Engine is set
)

// StatusEvent is one thing that happened during the flight, worded by the
// webview from its kind.
type StatusEvent struct {
	ID   int       `json:"id"` // unique within the flight, rising
	At   time.Time `json:"at"`
	Kind string    `json:"kind"` // a phase id or an Event* value
	// Value is the number that goes with the kind: fuel in pounds for
	// pushback, the touchdown's fpm for after_landing, percent for flaps_set.
	Value int `json:"value"`
	// Engine is the engine's number from 1, 0 for other kinds.
	Engine int `json:"engine"`
}

// FlightStatus is what the tracking panel shows of the flight under way.
type FlightStatus struct {
	Phase  string        `json:"phase"`  // "" while no flight is tracked
	Events []StatusEvent `json:"events"` // newest first
}
