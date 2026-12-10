package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	displaypkg "github.com/MateEke/picture-frame/internal/display"
	"github.com/MateEke/picture-frame/internal/httpapi"
	"github.com/MateEke/picture-frame/internal/state"
	"github.com/MateEke/picture-frame/internal/testutil"
)

// fakeSysfs builds a sysfs-like tree under a temp dir and returns its base.
// DRM connectors carry "status" and "edid" files so the attached-only filter can be exercised.
func fakeSysfs(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	// connector dir -> status file contents ("" means no status file written) and edid.
	connectors := map[string]struct {
		status string
		edid   bool
	}{
		"card0-HDMI-A-1": {"connected\n", true},
		"card0-eDP-1":    {"connected\n", false}, // a panel needs no EDID
		"card0-HDMI-A-2": {"connected\n", false}, // forced on, nothing attached: excluded
		"card1-DP-1":     {"disconnected\n", false},
		"card1-HDMI-A-1": {"connected\n", true},  // same connector, second card: deduped
		"card1-VGA-1":    {"", false},            // no status file: excluded
		"card2-":         {"connected\n", false}, // empty connector name: skipped
	}
	mkdir := func(rel string) {
		if err := os.MkdirAll(filepath.Join(base, rel), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
	}
	write := func(rel string, data []byte) {
		if err := os.WriteFile(filepath.Join(base, rel), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	mkdir("bluetooth/hci0")
	mkdir("bluetooth/hci1")
	mkdir("bluetooth/hci1:71") // live connection node, not a controller: excluded
	mkdir("drm/card0")         // no connector suffix: not matched by card*-*
	mkdir("drm/renderD128")    // unrelated node
	for dir, c := range connectors {
		mkdir(filepath.Join("drm", dir))
		if c.status != "" {
			write(filepath.Join("drm", dir, "status"), []byte(c.status))
		}
		if c.edid {
			write(filepath.Join("drm", dir, "edid"), []byte{0x00, 0xff})
		}
	}
	return base
}

func TestEnumerateDevicesViaRoute(t *testing.T) {
	srv := httpapi.NewServer(httpapi.Config{
		Log:          testutil.NopLogger(),
		Screen:       &mockScreen{},
		Bus:          state.NewBus(),
		KioskBeater:  &fakeBeater{},
		SysfsBase:    fakeSysfs(t),
		ActiveOutput: "HDMI-A-1",
	})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/devices", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var body httpapi.SystemDevicesBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	wantBT := []string{"hci0", "hci1"}
	if !reflect.DeepEqual(body.BluetoothAdapters, wantBT) {
		t.Errorf("bluetooth_adapters: got %v, want %v", body.BluetoothAdapters, wantBT)
	}
	// Attached only, deduped across cards, ASCII-sorted (uppercase first).
	wantOut := []string{"HDMI-A-1", "eDP-1"}
	if !reflect.DeepEqual(body.DisplayOutputs, wantOut) {
		t.Errorf("display_outputs: got %v, want %v", body.DisplayOutputs, wantOut)
	}
	if body.ActiveOutput != "HDMI-A-1" {
		t.Errorf("active_output: got %q, want HDMI-A-1", body.ActiveOutput)
	}
}

func TestEnumerateDevicesMissingSysfsIsEmpty(t *testing.T) {
	srv := httpapi.NewServer(httpapi.Config{
		Log:         testutil.NopLogger(),
		Screen:      &mockScreen{},
		Bus:         state.NewBus(),
		KioskBeater: &fakeBeater{},
		SysfsBase:   filepath.Join(t.TempDir(), "absent"),
	})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/devices", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var body httpapi.SystemDevicesBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.BluetoothAdapters) != 0 {
		t.Errorf("bluetooth_adapters: got %v, want empty", body.BluetoothAdapters)
	}
	if len(body.DisplayOutputs) != 0 {
		t.Errorf("display_outputs: got %v, want empty", body.DisplayOutputs)
	}
}

func TestDevicesRotationSupported(t *testing.T) {
	cases := []struct {
		name    string
		rotator httpapi.RotationController
		want    bool
	}{
		{"nil rotator", nil, false},
		{"unsupported", displaypkg.NewMockRotator(false), false},
		{"supported", displaypkg.NewMockRotator(true), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httpapi.NewServer(httpapi.Config{
				Log:         testutil.NopLogger(),
				Screen:      &mockScreen{},
				Bus:         state.NewBus(),
				KioskBeater: &fakeBeater{},
				SysfsBase:   filepath.Join(t.TempDir(), "absent"),
				Rotator:     tc.rotator,
			})
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/devices", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}
			var body httpapi.SystemDevicesBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.RotationSupported != tc.want {
				t.Errorf("rotation_supported = %v, want %v", body.RotationSupported, tc.want)
			}
		})
	}
}
