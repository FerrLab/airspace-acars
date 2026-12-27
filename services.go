package main

// This file defines thin Wails service wrappers that delegate to the App layer.
// They exist in package main because Wails v3 binding generation requires
// service types to be defined in the scanned package.
//
// These are the "User Action Port" from the hexagonal architecture,
// split into domain-specific services to preserve frontend binding compatibility.

import (
	"airspace-acars/internal/app"
	"airspace-acars/internal/domain"
	"airspace-acars/internal/profiles"
)

// --- FlightDataService: sim connection, data streaming, recording ---

type FlightDataService struct{ app *app.App }

func (s *FlightDataService) ConnectSim(simType string) (string, error) {
	return s.app.ConnectSim(simType)
}
func (s *FlightDataService) DisconnectSim()           { s.app.DisconnectSim() }
func (s *FlightDataService) IsConnected() bool        { return s.app.IsConnected() }
func (s *FlightDataService) ConnectedAdapter() string { return s.app.ConnectedAdapter() }
func (s *FlightDataService) GetFlightDataNow() (*domain.FlightData, error) {
	return s.app.GetFlightDataNow()
}
func (s *FlightDataService) StartRecording() error { return s.app.StartRecording() }
func (s *FlightDataService) StopRecording()        { s.app.StopRecording() }
func (s *FlightDataService) IsRecording() bool     { return s.app.IsRecording() }
func (s *FlightDataService) GetRecordingInfo() map[string]interface{} {
	return s.app.GetRecordingInfo()
}
func (s *FlightDataService) ExportCSV(filePath string) error { return s.app.ExportCSV(filePath) }

// --- FlightService: flight state, start/stop/finish, booking, pilot ---

type FlightService struct{ app *app.App }

func (s *FlightService) GetFlightState() string { return s.app.GetFlightState() }
func (s *FlightService) GetActiveFlightInfo() map[string]string {
	return s.app.GetActiveFlightInfo()
}

// GetFlightStatus is the tracking panel's phase and recent events.
func (s *FlightService) GetFlightStatus() domain.FlightStatus { return s.app.GetFlightStatus() }
func (s *FlightService) GetFlightRoute() (*domain.FlightRoute, error) {
	return s.app.GetFlightRoute()
}
func (s *FlightService) GetBooking() (map[string]interface{}, error) { return s.app.GetBooking() }
func (s *FlightService) GetPilot() (map[string]interface{}, error)   { return s.app.GetPilot() }
func (s *FlightService) StartFlight(callsign, departure, arrival, bookingID string) error {
	return s.app.StartFlight(callsign, departure, arrival, bookingID)
}
func (s *FlightService) StopFlight() error   { return s.app.StopFlight() }
func (s *FlightService) FinishFlight() error { return s.app.FinishFlight() }
func (s *FlightService) CancelFinish() error { return s.app.CancelFinish() }
func (s *FlightService) QuitApp()            { s.app.QuitFunc() }

// --- AuthService: tenant selection, device-code OAuth ---

type AuthService struct{ app *app.App }

func (s *AuthService) FetchTenants() ([]domain.Tenant, error) { return s.app.FetchTenants() }
func (s *AuthService) SelectTenant(d string)                  { s.app.SelectTenant(d) }
func (s *AuthService) RequestDeviceCode() (*domain.DeviceCodeResponse, error) {
	return s.app.RequestDeviceCode()
}
func (s *AuthService) PollForToken(authToken string) (*domain.TokenResponse, error) {
	return s.app.PollForToken(authToken)
}
func (s *AuthService) OpenAuthorizationURL(userCode string) error {
	return s.app.OpenAuthorizationURL(userCode)
}
func (s *AuthService) SetToken(token string) { s.app.SetToken(token) }

// --- ChatService: messages ---

type ChatService struct{ app *app.App }

// NOTAMService exposes read-only company notices using the selected tenant.
type NOTAMService struct{ app *app.App }

func (s *NOTAMService) GetNOTAMs(page int) (*domain.NOTAMPage, error) {
	return s.app.GetNOTAMs(page)
}

func (s *NOTAMService) GetNOTAM(id string) (*domain.NOTAMDetail, error) {
	return s.app.GetNOTAM(id)
}

// DocumentService exposes read-only company documents, manuals, and briefings using the selected tenant.
type DocumentService struct{ app *app.App }

func (s *DocumentService) GetDocuments(page int, parentID string, search string) (*domain.DocumentPage, error) {
	return s.app.GetDocuments(page, parentID, search)
}

func (s *DocumentService) GetDocument(id string) (*domain.DocumentDetail, error) {
	return s.app.GetDocument(id)
}

func (s *DocumentService) OpenDocumentURL(rawURL string) error {
	return s.app.OpenDocumentURL(rawURL)
}

// FlightLogService exposes read-only pilot flights history and logbook stats.
type FlightLogService struct{ app *app.App }

func (s *FlightLogService) GetMyFlights(page int, limit int) (*domain.MyFlightsResponse, error) {
	return s.app.GetMyFlights(page, limit)
}

// GetFlightDetail returns one of the pilot's flights with its landing,
// takeoff, score and points analysis.
func (s *FlightLogService) GetFlightDetail(id string) (*domain.FlightDetailResponse, error) {
	return s.app.GetFlightDetail(id)
}

// GetFlightTrack returns the flight's recorded positions in time order.
func (s *FlightLogService) GetFlightTrack(id string) (*domain.FlightTrackResponse, error) {
	return s.app.GetFlightTrack(id)
}
func (s *ChatService) GetMessages(page int) (*domain.MessagesResponse, error) {
	return s.app.GetMessages(page)
}
func (s *ChatService) SendMessage(message string) (*domain.ChatMessage, error) {
	return s.app.SendMessage(message)
}
func (s *ChatService) ConfirmMessage(messageID int) error { return s.app.ConfirmMessage(messageID) }

// --- AudioService: sound instructions, cached audio ---

type AudioService struct{ app *app.App }

func (s *AudioService) FetchSoundInstructions() ([]domain.SoundInstruction, error) {
	return s.app.FetchSoundInstructions()
}
func (s *AudioService) GetAudioData(filename string) (*domain.AudioData, error) {
	return s.app.GetAudioData(filename)
}
func (s *AudioService) ClearCache() { s.app.ClearCache() }

// --- AttendantService: the flight attendant ---

// AttendantService plays the airline's cabin announcements: the webview's
// player pulls clips from it, and the Flight Attendant tab shows and steers it.
type AttendantService struct{ app *app.App }

// GetSnapshot returns everything the Flight Attendant tab shows.
func (s *AttendantService) GetSnapshot() domain.AttendantSnapshot {
	return s.app.GetAttendantSnapshot()
}

// TakeClip hands the player the next clip, or nil when none is waiting.
func (s *AttendantService) TakeClip() *domain.AttendantClip { return s.app.TakeAttendantClip() }

// ClipFinished reports that a clip played to the end.
func (s *AttendantService) ClipFinished(id string) { s.app.AttendantClipFinished(id) }

// ClipFailed reports that a clip could not be played.
func (s *AttendantService) ClipFailed(id string) { s.app.AttendantClipFailed(id) }

// Skip cuts the current announcement short.
func (s *AttendantService) Skip() { s.app.SkipAttendantClip() }

// Replay plays the last announcement again.
func (s *AttendantService) Replay() { s.app.ReplayAttendantClip() }

// StopAll silences the cabin until the next phase.
func (s *AttendantService) StopAll() { s.app.StopAttendant() }

// PlayPhase plays a phase's lines now; service picks a meal service.
func (s *AttendantService) PlayPhase(phase string, service int) error {
	return s.app.PlayAttendantPhase(phase, service)
}

// SetEnabled turns the flight attendant on or off and remembers it.
func (s *AttendantService) SetEnabled(enabled bool) error {
	return s.app.SetAttendantEnabled(enabled)
}

// --- SettingsService: user preferences ---

type SettingsService struct{ app *app.App }

func (s *SettingsService) GetSettings() domain.Settings { return s.app.GetSettings() }
func (s *SettingsService) UpdateSettings(settings domain.Settings) error {
	return s.app.UpdateSettings(settings)
}

// --- UpdateService: self-update ---

type UpdateService struct{ app *app.App }

func (s *UpdateService) GetCurrentVersion() string                   { return s.app.GetCurrentVersion() }
func (s *UpdateService) CheckForUpdate() (*domain.UpdateInfo, error) { return s.app.CheckForUpdate() }
func (s *UpdateService) ApplyUpdate() error                          { return s.app.ApplyUpdate() }
func (s *UpdateService) TailLogs(n int) ([]string, error)            { return s.app.TailLogs(n) }

// --- ProfileService: aircraft profiles ---

type ProfileService struct{ app *app.App }

func (s *ProfileService) ListProfiles() []profiles.Info    { return s.app.ListProfiles() }
func (s *ProfileService) GetActiveProfile() *profiles.Plan { return s.app.GetActiveProfile() }
func (s *ProfileService) ReloadProfiles() error            { return s.app.ReloadProfiles() }
func (s *ProfileService) ProfilesDir() string              { return s.app.ProfilesDir() }

// --- DiscordService: presence toggle ---

type DiscordService struct{ app *app.App }

func (s *DiscordService) SetEnabled(enabled bool) { s.app.SetDiscordEnabled(enabled) }

// --- DebugService: the debug tab ---

type DebugService struct{ app *app.App }

func (s *DebugService) GetDebugSnapshot() domain.DebugSnapshot { return s.app.DebugSnapshot() }
