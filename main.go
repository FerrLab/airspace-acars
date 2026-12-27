package main

import (
	"context"
	"embed"
	_ "embed"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"airspace-acars/internal/adapters/airspace"
	discordadapter "airspace-acars/internal/adapters/discord"
	"airspace-acars/internal/adapters/gsx"
	simconnectadapter "airspace-acars/internal/adapters/simconnect"
	"airspace-acars/internal/adapters/storage"
	wailsadapter "airspace-acars/internal/adapters/wails"
	"airspace-acars/internal/adapters/winaudio"
	windowadapter "airspace-acars/internal/adapters/window"
	"airspace-acars/internal/adapters/xplane"
	"airspace-acars/internal/adapters/xplane/aptdat"
	"airspace-acars/internal/app"
	"airspace-acars/internal/domain"
	"airspace-acars/internal/profiles"
	"airspace-acars/observability"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func init() {
	application.RegisterEvent[*domain.FlightData]("flight-data")
	application.RegisterEvent[bool]("recording-state")
	application.RegisterEvent[string]("connection-state")
	application.RegisterEvent[string]("flight-state")
	application.RegisterEvent[bool]("update-check-done")
	application.RegisterEvent[string]("auto-flight-start")
	application.RegisterEvent[string]("auto-flight-finish")
	application.RegisterEvent[domain.AutoFlightSkip]("auto-flight-skipped")
	application.RegisterEvent[string]("flight-arrival-changed")
	application.RegisterEvent[bool]("request-window-close")
	application.RegisterEvent[*profiles.Plan]("aircraft-profile")
	application.RegisterEvent[bool]("session-expired")
	// The flight attendant: a clip is waiting (consumed by
	// use-attendant-player.ts), a clip must be cut short (the same), and a
	// fresh snapshot for the Flight Attendant tab (use-attendant.ts).
	application.RegisterEvent[bool]("attendant-clip-ready")
	application.RegisterEvent[string]("attendant-interrupt")
	application.RegisterEvent[*domain.AttendantSnapshot]("attendant-state")
	// The tracking panel's phase and events (use-flight-status.ts).
	application.RegisterEvent[*domain.FlightStatus]("flight-status")
}

func main() {
	shutdown, err := observability.Init("airspace-acars", domain.Version)
	if err != nil {
		log.Fatal("failed to init observability:", err)
	}
	defer shutdown(context.Background())

	// --- Create Wails application ---
	// It comes before anything else touches the disk because a second launch
	// ends inside New: it hands over to the copy already open and exits, and
	// must not open the database or settings that copy owns. Services are
	// registered below, once the app they wrap exists.
	var appInstance *app.App
	// showOnRelaunch holds showWindow once the window exists. Wails calls the
	// second-launch handler on its own goroutine at any point after New, so
	// the handoff is atomic and a launch that arrives earlier finds nothing
	// to show yet.
	var showOnRelaunch atomic.Pointer[func()]
	wailsApp := application.New(application.Options{
		Name:        "Airspace ACARS",
		Description: "Flight Simulator ACARS Desktop Application",
		SingleInstance: singleInstance(func() {
			if show := showOnRelaunch.Load(); show != nil {
				(*show)()
			}
		}),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			// /documents/{id}/pdf streams a library PDF fetched with the
			// pilot token, so the Documents tab can render it in place.
			// appInstance is read per request because it does not exist
			// yet; no request arrives before Run.
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					appInstance.DocumentPDFMiddleware(next).ServeHTTP(w, r)
				})
			},
		},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	// --- Inject embedded DLL into SimConnect adapter ---
	simconnectadapter.EmbeddedDLL = embeddedSimConnectDLL

	// --- Create adapters ---
	airspaceAdapter := airspace.NewAdapter()
	wailsEmitter := wailsadapter.NewAdapter()
	discordAdapter := discordadapter.NewAdapter()

	db, err := storage.NewSQLiteAdapter()
	if err != nil {
		log.Fatal("failed to init database:", err)
	}
	defer db.Close()

	// X-Plane's airports are read from its installation, which is found from
	// the running simulator unless the pilot has named a folder. The source
	// outlives any one connection so its index is built once per session.
	xplaneLayouts := aptdat.NewSource(func() string { return appInstance.GetSettings().XPlanePath })

	// --- Create app instance (inject adapters) ---
	appInstance = app.NewApp(
		airspaceAdapter,
		wailsEmitter,
		db,
		discordAdapter,
		func() domain.SimConnector { return simconnectadapter.NewAdapter() },
		func(host string, port int) domain.SimConnector {
			return xplane.NewAdapter(host, port, xplaneLayouts)
		},
	)

	// GSX's ground services feed the flight attendant. The client retries
	// quietly for as long as GSX is not running.
	gsxClient := gsx.NewClient(gsx.DefaultURL)
	appInstance.GSX = gsxClient
	gsxClient.Start()
	defer gsxClient.Stop()

	// Initialize settings and audio cache
	appInstance.InitSettings()
	appInstance.InitAudioCache()
	appInstance.InitProfiles()

	// --- Create service wrappers (User Action Port for Wails) ---
	flightDataSvc := &FlightDataService{app: appInstance}
	flightSvc := &FlightService{app: appInstance}
	authSvc := &AuthService{app: appInstance}
	chatSvc := &ChatService{app: appInstance}
	notamSvc := &NOTAMService{app: appInstance}
	documentSvc := &DocumentService{app: appInstance}
	audioSvc := &AudioService{app: appInstance}
	settingsSvc := &SettingsService{app: appInstance}
	updateSvc := &UpdateService{app: appInstance}
	discordSvc := &DiscordService{app: appInstance}
	profileSvc := &ProfileService{app: appInstance}
	flightLogSvc := &FlightLogService{app: appInstance}
	debugSvc := &DebugService{app: appInstance}
	attendantSvc := &AttendantService{app: appInstance}

	for _, svc := range []application.Service{
		application.NewService(flightDataSvc),
		application.NewService(flightSvc),
		application.NewService(authSvc),
		application.NewService(chatSvc),
		application.NewService(notamSvc),
		application.NewService(documentSvc),
		application.NewService(audioSvc),
		application.NewService(settingsSvc),
		application.NewService(updateSvc),
		application.NewService(discordSvc),
		application.NewService(profileSvc),
		application.NewService(flightLogSvc),
		application.NewService(debugSvc),
		application.NewService(attendantSvc),
	} {
		wailsApp.RegisterService(svc)
	}

	// Wire the Wails app back to the emitter
	windowMgr := windowadapter.New("")
	wailsEmitter.SetApp(wailsApp)

	windowOpts := application.WebviewWindowOptions{
		Title:  "Airspace ACARS",
		Width:  domain.DefaultWindowWidth,
		Height: domain.DefaultWindowHeight,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(10, 10, 10),
		URL:              "/",
	}
	initial := windowMgr.InitialBounds()
	windowOpts.Width = initial.Width
	windowOpts.Height = initial.Height
	if initial.HasPosition {
		windowOpts.X = initial.X
		windowOpts.Y = initial.Y
		windowOpts.InitialPosition = application.WindowXY
	} else {
		windowOpts.InitialPosition = application.WindowCentered
	}
	windowOpts.StartState = application.WindowStateNormal
	windowOpts.Hidden = initial.Hidden

	// --- Create window ---
	window := wailsApp.Window.NewWithOptions(windowOpts)
	wrappedWin := wailsWindow{w: window}

	changed := func(*application.WindowEvent) { windowMgr.ScheduleObserve(wrappedWin) }
	for _, ev := range []events.WindowEventType{
		events.Common.WindowDidResize,
		events.Common.WindowDidMove,
		events.Common.WindowMaximise,
		events.Common.WindowUnMaximise,
		events.Common.WindowFullscreen,
		events.Common.WindowUnFullscreen,
	} {
		window.OnWindowEvent(ev, changed)
	}

	var once sync.Once
	reveal := func() {
		once.Do(func() {
			var screens []*application.Screen
			if wailsApp.Screen != nil {
				screens = wailsApp.Screen.GetAll()
			}
			windowMgr.Reveal(wrappedWin, screenBounds(screens))
		})
	}

	if windowMgr.StartsHidden() {
		// The runtime-ready event also fires on every reload in development;
		// once makes only the first count.
		window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { reveal() })
		time.AfterFunc(windowadapter.RevealTimeout, func() {
			defer observability.Recover()
			reveal()
		})
	}

	// Both quit paths run off the UI thread (a service call and a menu
	// callback), which the flush waits on to read the window.
	quit := func() {
		windowMgr.Flush(wrappedWin)
		wailsApp.Quit()
	}
	appInstance.QuitFunc = quit

	showWindow := func() {
		reveal()
		window.Show()
		window.Focus()
	}

	showOnRelaunch.Store(&showWindow)

	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if appInstance.GetSettings().ConfirmCloseApp {
			wailsApp.Event.Emit("request-window-close", true)
			showWindow()
			e.Cancel()
			return
		}
		window.Hide()
		e.Cancel()
	})

	// --- System tray ---
	trayLabels := map[string][2]string{
		"en": {"Show", "Quit"},
		"es": {"Mostrar", "Salir"},
		"pt": {"Mostrar", "Sair"},
		"fr": {"Afficher", "Quitter"},
	}
	lang := appInstance.GetSettings().Language
	labels := trayLabels[lang]
	if labels == [2]string{} {
		labels = trayLabels["en"]
	}
	trayMenu := wailsApp.NewMenu()
	trayMenu.Add(labels[0]).OnClick(func(ctx *application.Context) {
		showWindow()
	})
	trayMenu.AddSeparator()
	trayMenu.Add(labels[1]).OnClick(func(ctx *application.Context) {
		quit()
	})

	systray := wailsApp.SystemTray.New()
	systray.SetIcon(appIcon)
	systray.SetTooltip("Airspace ACARS")
	systray.SetMenu(trayMenu)
	systray.OnClick(func() {
		showWindow()
	})

	// --- Start background services ---
	appInstance.StartDiscordLoop()

	// Keep the Windows volume mixer showing the ACARS rather than the
	// webview that actually plays its audio. No-op on other platforms.
	audioLabelCtx, stopAudioLabelling := context.WithCancel(context.Background())
	defer stopAudioLabelling()
	go func() {
		defer observability.Recover()
		winaudio.Start(audioLabelCtx, "Airspace ACARS")
	}()

	go func() {
		defer observability.Recover()
		time.Sleep(time.Second)

		appInstance.AutoUpdate()
		wailsApp.Event.Emit("update-check-done", true)

		appInstance.AutoConnectLoop()
	}()

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

// wailsWindow wraps *application.WebviewWindow to satisfy windowadapter.Window
// without exposing Wails types through the adapter interface.
type wailsWindow struct {
	w *application.WebviewWindow
}

func (w wailsWindow) IsMaximised() bool    { return w.w.IsMaximised() }
func (w wailsWindow) IsFullscreen() bool   { return w.w.IsFullscreen() }
func (w wailsWindow) IsMinimised() bool    { return w.w.IsMinimised() }
func (w wailsWindow) Size() (int, int)     { return w.w.Size() }
func (w wailsWindow) Position() (int, int) { return w.w.Position() }
func (w wailsWindow) SetBounds(x, y, width, height int) {
	w.w.SetBounds(application.Rect{X: x, Y: y, Width: width, Height: height})
}
func (w wailsWindow) Center()     { w.w.Center() }
func (w wailsWindow) Maximise()   { w.w.Maximise() }
func (w wailsWindow) Fullscreen() { w.w.Fullscreen() }
func (w wailsWindow) Show()       { w.w.Show() }

// screenBounds converts Wails' displays to the domain's, preferring the work
// area, which excludes the taskbar.
func screenBounds(screens []*application.Screen) []domain.ScreenBounds {
	var out []domain.ScreenBounds
	for _, s := range screens {
		if s == nil {
			continue
		}
		area := s.WorkArea
		if area.Width == 0 || area.Height == 0 {
			area = s.Bounds
		}
		out = append(out, domain.ScreenBounds{
			X: area.X, Y: area.Y, Width: area.Width, Height: area.Height,
			Primary: s.IsPrimary,
		})
	}
	return out
}
