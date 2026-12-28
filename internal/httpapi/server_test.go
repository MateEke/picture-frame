package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MateEke/picture-frame/internal/config"
	"github.com/MateEke/picture-frame/internal/display"
	"github.com/MateEke/picture-frame/internal/httpapi"
	"github.com/MateEke/picture-frame/internal/library"
	"github.com/MateEke/picture-frame/internal/state"
	"github.com/MateEke/picture-frame/internal/testutil"
	"github.com/MateEke/picture-frame/web"
)

// mockScreen is a minimal ScreenController for handler tests. On/Off flip both
// power and auto, mirroring display.Screen's coupling.
type mockScreen struct {
	on         bool
	auto       bool
	onErr      error
	offErr     error
	wakes      atomic.Int32
	reconciles atomic.Int32
}

func (m *mockScreen) On(context.Context) error {
	if m.onErr != nil {
		return m.onErr
	}
	m.on, m.auto = true, true
	return nil
}

func (m *mockScreen) Off(context.Context) error {
	if m.offErr != nil {
		return m.offErr
	}
	m.on, m.auto = false, false
	return nil
}

func (m *mockScreen) Wake(context.Context) error {
	if m.onErr != nil {
		return m.onErr
	}
	m.wakes.Add(1)
	m.on, m.auto = true, true
	return nil
}

func (m *mockScreen) State() bool { return m.on }

func (m *mockScreen) Auto() bool { return m.auto }

func (m *mockScreen) Reconcile(context.Context) { m.reconciles.Add(1) }

func newTestServer(t *testing.T) (http.Handler, *mockScreen) {
	t.Helper()
	m := &mockScreen{}
	srv := httpapi.NewServer(httpapi.Config{
		Log:    testutil.NopLogger(),
		Screen: m,
		Bus:    state.NewBus(),
	})
	return srv, m
}

func TestHealthz(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d, want 204", rec.Code)
	}
}

func TestScreenEndpoint(t *testing.T) {
	cases := []struct {
		body   string
		status int
	}{
		{`{"state":"on"}`, http.StatusNoContent},
		{`{"state":"off"}`, http.StatusNoContent},
		{`{"state":"invalid"}`, http.StatusUnprocessableEntity},
		{`not json`, http.StatusBadRequest},
	}

	for _, tc := range cases {
		srv, _ := newTestServer(t)
		req := httptest.NewRequest(http.MethodPost, "/api/screen",
			bytes.NewBufferString(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("body=%q: got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
}

func TestGetScreenState(t *testing.T) {
	srv, m := newTestServer(t)

	// Initial state: off
	req := httptest.NewRequest(http.MethodGet, "/api/screen", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"off"`) {
		t.Errorf("expected off in body, got %s", rec.Body.String())
	}

	// Turn on, re-check
	_ = m.On(context.Background())
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/screen", nil))
	if !strings.Contains(rec.Body.String(), `"on"`) {
		t.Errorf("expected on in body, got %s", rec.Body.String())
	}
}

type fakeSchedule struct {
	next display.NextChange
	ok   bool
}

func (f fakeSchedule) Next() (display.NextChange, bool) { return f.next, f.ok }

func getScreenWithSchedule(t *testing.T, sched httpapi.ScreenSchedule) map[string]any {
	t.Helper()
	srv := httpapi.NewServer(httpapi.Config{Log: testutil.NopLogger(), Screen: &mockScreen{}, Schedule: sched, Bus: state.NewBus()})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/screen", nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestGetScreenNextChange(t *testing.T) {
	at := time.Date(2026, 10, 18, 7, 0, 0, 0, time.UTC)
	body := getScreenWithSchedule(t, fakeSchedule{
		next: display.NextChange{At: at, On: true, Clock: config.Clock{Hour: 7}}, ok: true,
	})
	want := map[string]any{"at": "2026-10-18T07:00:00Z", "on": true, "time": "07:00"}
	if !reflect.DeepEqual(body["next_change"], want) {
		t.Errorf("next_change = %v, want %v", body["next_change"], want)
	}
}

func TestGetScreenNoNextChange(t *testing.T) {
	for name, sched := range map[string]httpapi.ScreenSchedule{"no scheduler": nil, "empty schedule": fakeSchedule{}} {
		t.Run(name, func(t *testing.T) {
			if body := getScreenWithSchedule(t, sched); body["next_change"] != nil {
				t.Errorf("next_change = %v, want absent", body["next_change"])
			}
		})
	}
}

func TestScreenPostTogglesAuto(t *testing.T) {
	srv, m := newTestServer(t)
	m.auto = true

	post := func(body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/screen",
			bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		srv.ServeHTTP(httptest.NewRecorder(), req)
	}

	post(`{"state":"off"}`)
	if m.auto {
		t.Fatal("auto must be off after POST off")
	}

	post(`{"state":"on"}`)
	if !m.auto {
		t.Fatal("auto must be on after POST on")
	}
}

func TestGetScreenStateIncludesAuto(t *testing.T) {
	srv, m := newTestServer(t)
	m.auto = true

	check := func(wantAuto string) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/screen", nil))
		if !strings.Contains(rec.Body.String(), wantAuto) {
			t.Errorf("expected %q in body, got: %s", wantAuto, rec.Body.String())
		}
	}

	check(`"auto":true`)
	m.auto = false
	check(`"auto":false`)
}

func TestPostScreenDisplayError(t *testing.T) {
	srv := httpapi.NewServer(httpapi.Config{
		Log:    testutil.NopLogger(),
		Screen: &mockScreen{onErr: errors.New("vcgencmd failed")},
		Bus:    state.NewBus(),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/screen",
		bytes.NewBufferString(`{"state":"on"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("got %d, want 500", rec.Code)
	}
}

func TestScreenStateChanges(t *testing.T) {
	srv, m := newTestServer(t)

	post := func(body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/screen",
			bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		srv.ServeHTTP(httptest.NewRecorder(), req)
	}

	post(`{"state":"on"}`)
	if !m.on {
		t.Fatal("expected display on")
	}
	post(`{"state":"off"}`)
	if m.on {
		t.Fatal("expected display off")
	}
}

// fakeBeater counts Beat() calls for handler tests.
type fakeBeater struct {
	calls       atomic.Int32
	lastVersion atomic.Value // string
}

func (b *fakeBeater) Beat(version string) {
	b.calls.Add(1)
	b.lastVersion.Store(version)
}

func TestHeartbeatEndpoint(t *testing.T) {
	beater := &fakeBeater{}
	srv := httpapi.NewServer(httpapi.Config{
		Log:         testutil.NopLogger(),
		Screen:      &mockScreen{},
		Bus:         state.NewBus(),
		KioskBeater: beater,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/heartbeat?version=v1.2.3", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("got %d, want 204", rec.Code)
	}
	if got := beater.calls.Load(); got != 1 {
		t.Errorf("expected Beat to be called once, got %d", got)
	}
	if got := beater.lastVersion.Load(); got != "v1.2.3" {
		t.Errorf("expected the frontend version to reach Beat, got %v", got)
	}
}

// assertAspectEvent checks the bus published a screen_aspect event exactly when
// an authoritative change occurred (for the admin preview).
func assertAspectEvent(t *testing.T, ch <-chan state.Event, want bool, val float64) {
	t.Helper()
	select {
	case e := <-ch:
		p, ok := e.Payload.(state.ScreenAspectPayload)
		if !want {
			t.Errorf("did not expect a bus event, got %v", e.Payload)
		} else if !ok || p.Aspect != val {
			t.Errorf("aspect event = %v, want %v", e.Payload, val)
		}
	default:
		if want {
			t.Error("expected a screen_aspect bus event")
		}
	}
}

// fakeAspectPlanner records SetScreenAspect/Invalidate for handler tests.
type fakeAspectPlanner struct {
	setCalls   int
	lastAspect float64
}

func (f *fakeAspectPlanner) SetScreenAspect(a float64) bool {
	changed := a != f.lastAspect
	f.setCalls++
	f.lastAspect = a
	return changed
}

func TestHeartbeatCountsOnlyOnDevice(t *testing.T) {
	cases := []struct {
		name, remoteAddr, header, value, size string
		wantBeat, wantSet                     bool
		wantVal                               float64
	}{
		{"loopback no proxy sets aspect", "127.0.0.1:5000", "", "", "&width=1920&height=1200", true, true, 1.6},
		{"non-loopback ignored", "10.0.0.5:5000", "", "", "&width=1920&height=1200", false, false, 0},
		{"loopback with X-Forwarded-For ignored", "127.0.0.1:5000", "X-Forwarded-For", "9.9.9.9", "&width=1920&height=1200", false, false, 0},
		{"loopback with X-Real-IP ignored", "127.0.0.1:5000", "X-Real-IP", "9.9.9.9", "&width=1920&height=1200", false, false, 0},
		{"loopback with Forwarded ignored", "127.0.0.1:5000", "Forwarded", "for=9.9.9.9", "&width=1920&height=1200", false, false, 0},
		{"zero width ignored", "127.0.0.1:5000", "", "", "&width=0&height=1200", true, false, 0},
		{"zero height ignored", "127.0.0.1:5000", "", "", "&width=1920&height=0", true, false, 0},
		{"no size still beats", "127.0.0.1:5000", "", "", "", true, false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planner := &fakeAspectPlanner{}
			beater := &fakeBeater{}
			bus := state.NewBus()
			srv := httpapi.NewServer(httpapi.Config{
				Log: testutil.NopLogger(), Screen: &mockScreen{}, Bus: bus,
				KioskBeater: beater, Planner: planner,
			})
			ch, unsub := bus.Subscribe()
			defer unsub()

			req := httptest.NewRequest(http.MethodPost, "/api/heartbeat?version=v1"+tc.size, nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.header != "" {
				req.Header.Set(tc.header, tc.value)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			if rec.Code != http.StatusNoContent {
				t.Fatalf("status %d, body %s", rec.Code, rec.Body)
			}
			if (planner.setCalls > 0) != tc.wantSet {
				t.Errorf("SetScreenAspect called=%v, want %v", planner.setCalls > 0, tc.wantSet)
			}
			if tc.wantSet && planner.lastAspect != tc.wantVal {
				t.Errorf("aspect = %v, want %v", planner.lastAspect, tc.wantVal)
			}
			if got := beater.calls.Load() == 1; got != tc.wantBeat {
				t.Errorf("beat recorded = %v, want %v", got, tc.wantBeat)
			}
			assertAspectEvent(t, ch, tc.wantSet, tc.wantVal)
		})
	}
}

type fakeSyncer struct {
	st       library.Status
	triggers int
}

func (f *fakeSyncer) Status() library.Status { return f.st }
func (f *fakeSyncer) Trigger()               { f.triggers++ }

func TestLibraryEndpointFS(t *testing.T) {
	srv := httpapi.NewServer(httpapi.Config{
		Log:         testutil.NopLogger(),
		Bus:         state.NewBus(),
		KioskBeater: &fakeBeater{},
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"backend":"fs"`) {
		t.Errorf("body: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"sync"`) {
		t.Errorf("fs backend should not include sync: %s", rec.Body.String())
	}
}

func TestLibraryEndpointImmichWithSyncerStatus(t *testing.T) {
	st := library.Status{
		LastSync:   time.Date(2026, 5, 28, 12, 0, 0, 0, time.UTC),
		AssetCount: 47,
		LastError:  "",
	}
	srv := httpapi.NewServer(httpapi.Config{
		Log:         testutil.NopLogger(),
		Bus:         state.NewBus(),
		KioskBeater: &fakeBeater{},
		Backend:     "immich",
		Syncer:      &fakeSyncer{st: st},
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`"backend":"immich"`, `"asset_count":47`, `"last_sync":"2026-05-28T12:00:00Z"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %s", want, body)
		}
	}
}

func TestSyncLibraryTriggersSyncer(t *testing.T) {
	syncer := &fakeSyncer{}
	srv := httpapi.NewServer(httpapi.Config{
		Log:         testutil.NopLogger(),
		Bus:         state.NewBus(),
		KioskBeater: &fakeBeater{},
		Backend:     "immich",
		Syncer:      syncer,
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/library/sync", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d", rec.Code)
	}
	if syncer.triggers != 1 {
		t.Errorf("expected Trigger to be called once, got %d", syncer.triggers)
	}
}

func TestSyncLibraryWithoutSyncerConflicts(t *testing.T) {
	srv := httpapi.NewServer(httpapi.Config{
		Log:         testutil.NopLogger(),
		Bus:         state.NewBus(),
		KioskBeater: &fakeBeater{},
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/library/sync", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d", rec.Code)
	}
}

// Hashed /app/immutable/ files cache hard; everything else, including the
// SPA fallback, revalidates.
func TestSPACacheHeaders(t *testing.T) {
	h := httpapi.NewServer(httpapi.Config{
		Log:        testutil.NopLogger(),
		Screen:     &mockScreen{},
		Bus:        state.NewBus(),
		Production: true,
	})

	var asset string
	err := fs.WalkDir(web.BuildFS, "build/app/immutable", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if asset == "" && !d.IsDir() {
			asset = strings.TrimPrefix(p, "build")
		}
		return nil
	})
	if err != nil || asset == "" {
		t.Fatalf("no immutable asset in embedded build (err=%v), run make build-ui", err)
	}

	cases := []struct {
		name, path, want string
	}{
		{"immutable asset", asset, "public, max-age=31536000, immutable"},
		{"index", "/", "no-cache"},
		{"spa fallback", "/admin/settings", "no-cache"},
		{"stale immutable hash falls back to index", "/app/immutable/gone.js", "no-cache"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: got %d, want 200", tc.path, rec.Code)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.want {
				t.Errorf("%s: Cache-Control %q, want %q", tc.path, got, tc.want)
			}

			req := httptest.NewRequest(http.MethodGet, tc.path, http.NoBody)
			req.RemoteAddr = "127.0.0.1:5000"
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s on the frame: Cache-Control %q, want no-store", tc.path, got)
			}
		})
	}
}

func TestScreenWakeEndpoint(t *testing.T) {
	handler, screen := newTestServer(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/screen/wake", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if screen.wakes.Load() != 1 {
		t.Errorf("wake calls = %d, want 1", screen.wakes.Load())
	}
}

func TestScreenWakeEndpointControllerError(t *testing.T) {
	handler, screen := newTestServer(t)
	screen.onErr = errors.New("wlopm failed")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/screen/wake", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

// Exposes the bus so tap-origin tests can observe touch events.
func newTouchTestServer(t *testing.T) (http.Handler, *state.Bus) {
	t.Helper()
	bus := state.NewBus()
	srv := httpapi.NewServer(httpapi.Config{
		Log:       testutil.NopLogger(),
		Screen:    &mockScreen{},
		Bus:       bus,
		Slideshow: &fakeSlideshow{},
	})
	return srv, bus
}

func touchedWithin(t *testing.T, ch <-chan state.Event) bool {
	t.Helper()
	for {
		select {
		case e := <-ch:
			if _, ok := e.Payload.(state.TouchPayload); ok {
				return true
			}
		case <-time.After(100 * time.Millisecond):
			return false
		}
	}
}

func TestKioskTapPublishesTouch(t *testing.T) {
	for _, path := range []string{"/api/screen/wake", "/api/slideshow/next", "/api/slideshow/prev"} {
		t.Run(path, func(t *testing.T) {
			handler, bus := newTouchTestServer(t)
			ch, unsub := bus.Subscribe()
			defer unsub()

			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.RemoteAddr = "127.0.0.1:54321"
			handler.ServeHTTP(httptest.NewRecorder(), req)

			if !touchedWithin(t, ch) {
				t.Errorf("%s from the on-device kiosk should publish a touch event", path)
			}
		})
	}
}

func TestRemoteRequestPublishesNoTouch(t *testing.T) {
	handler, bus := newTouchTestServer(t)
	ch, unsub := bus.Subscribe()
	defer unsub()

	req := httptest.NewRequest(http.MethodPost, "/api/slideshow/next", nil) // RemoteAddr is 192.0.2.1
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if touchedWithin(t, ch) {
		t.Error("a remote admin advancing the slideshow is not a screen touch")
	}
}

func TestProxiedRequestPublishesNoTouch(t *testing.T) {
	handler, bus := newTouchTestServer(t)
	ch, unsub := bus.Subscribe()
	defer unsub()

	// A phone behind a reverse proxy: loopback peer, but forwarded.
	req := httptest.NewRequest(http.MethodPost, "/api/slideshow/next", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("X-Forwarded-For", "10.0.0.5")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if touchedWithin(t, ch) {
		t.Error("a proxied request must not count as a screen touch")
	}
}

func TestTouchRecordedWhenWakeFails(t *testing.T) {
	bus := state.NewBus()
	screen := &mockScreen{onErr: errors.New("wlopm failed")}
	handler := httpapi.NewServer(httpapi.Config{Log: testutil.NopLogger(), Screen: screen, Bus: bus})
	ch, unsub := bus.Subscribe()
	defer unsub()

	req := httptest.NewRequest(http.MethodPost, "/api/screen/wake", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !touchedWithin(t, ch) {
		t.Error("a tap that fails to wake the panel is still a touch")
	}
}
