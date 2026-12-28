package wifi

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MateEke/picture-frame/internal/testutil"
)

type fakeCommander struct {
	mu      sync.Mutex
	replies map[string]fakeReply
	calls   []string
}

type fakeReply struct {
	out []byte
	err error
}

func newFake() *fakeCommander {
	return &fakeCommander{replies: map[string]fakeReply{}}
}

func (f *fakeCommander) set(prefix string, out string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies[prefix] = fakeReply{out: []byte(out), err: err}
}

func (f *fakeCommander) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	f.mu.Lock()
	f.calls = append(f.calls, key)
	f.mu.Unlock()

	f.mu.Lock()
	defer f.mu.Unlock()
	// Match longest prefix first.
	best, bestLen := fakeReply{}, -1
	for prefix, reply := range f.replies {
		if strings.HasPrefix(key, prefix) && len(prefix) > bestLen {
			best, bestLen = reply, len(prefix)
		}
	}
	return best.out, best.err
}

func (f *fakeCommander) called(substr string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.Contains(c, substr) {
			return true
		}
	}
	return false
}

// calledBefore reports whether a call containing first was recorded before any
// call containing second.
func (f *fakeCommander) calledBefore(first, second string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	firstIdx := -1
	for i, c := range f.calls {
		if strings.Contains(c, first) {
			firstIdx = i
			break
		}
	}
	if firstIdx == -1 {
		return false
	}
	for _, c := range f.calls[firstIdx+1:] {
		if strings.Contains(c, second) {
			return true
		}
	}
	return false
}

// bootWait advances the fake clock past radioSettle so post-boot assertions don't race.
func bootWait(t *testing.T) {
	t.Helper()
	synctest.Wait()
	time.Sleep(radioSettle + time.Second) //nolint:forbidigo
	synctest.Wait()
}

func newTestManager(cfg Config, fake Commander) *Manager {
	m := New(testutil.NopLogger(), cfg)
	m.nmcli = fake
	return m
}

func defaultCfg() Config {
	return Config{
		APTimeoutMinutes:    3,
		ScanIntervalMinutes: 5,
		APSSID:              "PictureFrame",
	}
}

const activeWiFiQuery = "nmcli -t -f GENERAL.DEVICE,IP4.ADDRESS,AP.IN-USE,AP.SSID-HEX,AP.SIGNAL,AP.SECURITY device show"

func activeWiFiReply(ssid string, signal int, security, ip string) string {
	return fmt.Sprintf("GENERAL.DEVICE:wlan0\nIP4.ADDRESS[1]:%s/24\nAP[1].IN-USE:*\nAP[1].SSID-HEX:%X\nAP[1].SIGNAL:%d\nAP[1].SECURITY:%s\n",
		ip, ssid, signal, security)
}

func setActiveWiFi(f *fakeCommander, ssid string, signal int, security, ip string) {
	f.set(activeWiFiQuery, activeWiFiReply(ssid, signal, security, ip), nil)
}

func setupConnectedFake(f *fakeCommander, ssid string) {
	f.set("nmcli -t -f STATE,CONNECTIVITY general status", "connected\nconnected:full", nil)
	setActiveWiFi(f, ssid, 80, "WPA2", "192.168.1.5")
	f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "hotspot:wifi:deactivated", nil)
	f.set("nmcli connection show hotspot", "connection.id: hotspot", nil)
	f.set("nmcli connection modify hotspot", "", nil)
}

func setupDisconnectedFake(f *fakeCommander) {
	f.set("nmcli -t -f STATE,CONNECTIVITY general status", "disconnected:none", nil)
	f.set(activeWiFiQuery, "", nil)
	f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "", nil)
	f.set("nmcli connection show hotspot", "connection.id: hotspot", nil)
	f.set("nmcli connection modify hotspot", "", nil)
	f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)
	f.set("nmcli device wifi rescan", "", nil)
	f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list", "", nil)
}

func TestStatusInitialState(t *testing.T) {
	m := newTestManager(defaultCfg(), newFake())
	s := m.Status()
	if s.Mode != ModeConnecting {
		t.Errorf("initial mode: got %q, want %q", s.Mode, ModeConnecting)
	}
	if !s.APEnabled {
		t.Error("ap_enabled should be true when APSSID is set")
	}
}

func TestStatusAPEnabledFalseWhenNoSSID(t *testing.T) {
	cfg := defaultCfg()
	cfg.APSSID = ""
	m := newTestManager(cfg, newFake())
	if m.Status().APEnabled {
		t.Error("ap_enabled should be false when APSSID is empty")
	}
}

func TestStatusAPHasPasswordReflectsConfig(t *testing.T) {
	cfg := defaultCfg()
	cfg.APPassword = "secret"
	if !newTestManager(cfg, newFake()).Status().APHasPassword {
		t.Error("ap_has_password should be true when an AP password is set")
	}
	cfg.APPassword = ""
	if newTestManager(cfg, newFake()).Status().APHasPassword {
		t.Error("ap_has_password should be false when no AP password is set")
	}
}

func TestRunConnectedOnBoot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupConnectedFake(f, "HomeWiFi")
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		s := m.Status()
		if s.Mode != ModeConnected {
			t.Errorf("mode: got %q, want %q", s.Mode, ModeConnected)
		}
		if s.SSID != "HomeWiFi" {
			t.Errorf("ssid: got %q, want HomeWiFi", s.SSID)
		}
		if !s.APEnabled {
			t.Error("ap_enabled should remain true")
		}
	})
}

func TestRunDisablesAPFallbackWhenHotspotProfileMissing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupDisconnectedFake(f)
		// The hotspot NM profile is absent, so AP fallback can't be raised and
		// must be cleared from both config and the published state.
		f.set("nmcli -t connection show hotspot", "", errors.New("not found"))

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		s := m.Status()
		if s.APEnabled {
			t.Error("ap_enabled should be false once the hotspot profile is found missing")
		}
		if s.APSSID != "" {
			t.Errorf("ap_ssid: got %q, want empty", s.APSSID)
		}
		if s.APHasPassword {
			t.Error("ap_has_password should be false after AP fallback is disabled")
		}
	})
}

func TestRunBootFastTrackNoKnownNetworks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupDisconnectedFake(f)
		// No known networks in scan.
		f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)
		f.set("nmcli connection up hotspot", "", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		s := m.Status()
		if s.Mode != ModeAP {
			t.Errorf("boot fast-track: mode = %q, want %q", s.Mode, ModeAP)
		}
		if s.SSID != "PictureFrame" {
			t.Errorf("boot fast-track: ssid = %q, want PictureFrame", s.SSID)
		}
	})
}

func TestRunBootFastTrackKnownNetworkPresent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		// First poll: disconnected.
		f.set("nmcli -t -f STATE,CONNECTIVITY general status", "disconnected:none", nil)
		f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "", nil)
		f.set("nmcli connection show hotspot", "connection.id: hotspot", nil)
		f.set("nmcli connection modify hotspot", "", nil)
		// Scan returns a known network.
		f.set("nmcli device wifi rescan", "", nil)
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list",
			`HomeWiFi:AA\:BB\:CC\:DD\:EE\:FF:Infra:6:130 Mbit/s:80:▂▄▆█:WPA2`, nil)
		// Profile is named after the provisioning tool, not the SSID.
		f.set("nmcli -t -f NAME,TYPE connection show", "netplan-wlan0-HomeWiFi:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-HomeWiFi", "HomeWiFi", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		s := m.Status()
		// Should stay disconnected, not fast-track to AP, because known network is in range.
		if s.Mode == ModeAP {
			t.Error("should not fast-track to AP when known network is in range")
		}
		if f.called("connection up hotspot") {
			t.Error("AP should not be activated when known network is in range")
		}
	})
}

func TestRunDormantNeverRaisesAP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		cfg := defaultCfg()
		cfg.APSSID = ""
		cfg.APTimeoutMinutes = 0

		f.set("nmcli -t -f STATE,CONNECTIVITY general status", "disconnected:none", nil)
		f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "", nil)
		f.set("nmcli connection show hotspot", "", errors.New("not found"))

		m := newTestManager(cfg, f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		// Advance well past any AP timeout.
		time.Sleep(10 * time.Minute)
		synctest.Wait()

		if f.called("connection up hotspot") {
			t.Error("dormant manager must not activate AP")
		}
		s := m.Status()
		if s.Mode == ModeAP {
			t.Errorf("mode: got %q, should never be AP in dormant mode", s.Mode)
		}
	})
}

func TestOnDisconnectedRechecksQuicklyWhileWaiting(t *testing.T) {
	// While disconnected and counting down to AP, re-poll on the fast cadence so an
	// NM autoconnect is reflected within seconds, not a full poll interval.
	f := newFake()
	f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "", nil) // AP not active
	m := newTestManager(defaultCfg(), f)
	m.booted = true // past boot, so no fast-track scan

	d := m.onDisconnected(context.Background(), WiFiState{})
	if d != recoverPollInterval {
		t.Errorf("disconnected recheck interval: got %v, want %v", d, recoverPollInterval)
	}
}

func TestRunAPActivatesAfterTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		cfg := defaultCfg()
		cfg.APTimeoutMinutes = 1

		// Always disconnected; hotspot profile present.
		f.set("nmcli -t -f STATE,CONNECTIVITY general status", "disconnected:none", nil)
		f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "", nil)
		f.set("nmcli connection show hotspot", "connection.id: hotspot", nil)
		f.set("nmcli connection modify hotspot", "", nil)
		f.set("nmcli device wifi rescan", "", nil)
		// Scan: one known network but don't make it "in range"; return empty list.
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list", "", nil)
		f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)
		f.set("nmcli connection up hotspot", "", nil)

		m := newTestManager(cfg, f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		// Boot fast-track fires and activates AP since no known networks in range.
		bootWait(t)

		s := m.Status()
		if s.Mode != ModeAP {
			t.Errorf("after timeout: mode = %q, want %q", s.Mode, ModeAP)
		}
	})
}

func TestConnectEnqueuesAndReturnsBusy(t *testing.T) {
	m := newTestManager(defaultCfg(), newFake())
	// Fill command channel.
	for range commandsBufferSize {
		err := m.Connect(context.Background(), "net", "pass", false)
		if err != nil && !errors.Is(err, ErrBusy) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	// Next call must return ErrBusy.
	if err := m.Connect(context.Background(), "net", "pass", false); !errors.Is(err, ErrBusy) {
		t.Errorf("expected ErrBusy, got %v", err)
	}
}

func TestForgetDeletesProfileByResolvedSSID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupConnectedFake(f, "OldNet")
		// The saved profile's connection-id differs from the SSID (netplan/imager
		// naming); Forget must resolve the SSID and delete by the real name.
		f.set("nmcli -t -f NAME,TYPE connection show", "netplan-wlan0-OldNet:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-OldNet", "OldNet", nil)
		f.set("nmcli connection delete netplan-wlan0-OldNet", "", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if err := m.Forget(ctx, "OldNet"); err != nil {
			t.Fatalf("Forget: %v", err)
		}
		if !f.called("connection delete netplan-wlan0-OldNet") {
			t.Error("should delete the profile by its resolved connection-id")
		}
		if f.called("connection delete OldNet") {
			t.Error("must not try to delete by the raw SSID")
		}
	})
}

func TestForgetUnknownSSIDErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupConnectedFake(f, "HomeWiFi")
		// Only the hotspot profile exists; nothing matches "Ghost".
		f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if err := m.Forget(ctx, "Ghost"); err == nil {
			t.Error("expected an error when no saved profile matches the SSID")
		}
	})
}

func TestForgetTreatsDeleteTimeoutAsSuccessWhenProfileGone(t *testing.T) {
	// Deleting the active connection can time out (exit 3) while NM tears the link
	// down, yet still remove the profile. If it's actually gone, that's success.
	f := newFake()
	f.set("nmcli -t -f NAME,TYPE connection show", "netplan-wlan0-Thor:802-11-wireless", nil)
	f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-Thor", "Thor", nil)
	f.set("nmcli connection delete netplan-wlan0-Thor", "Error: Timeout expired (10 seconds)", errors.New("exit status 3"))
	// Verification: the profile no longer exists (nmcli show errors).
	f.set("nmcli -t -f NAME connection show netplan-wlan0-Thor", "", errors.New("exit status 10"))

	m := newTestManager(defaultCfg(), f)
	if err := m.forgetSSID(context.Background(), "Thor"); err != nil {
		t.Errorf("delete timeout but profile gone should succeed, got %v", err)
	}
}

func TestForgetFailsWhenDeleteFailsAndProfileRemains(t *testing.T) {
	f := newFake()
	f.set("nmcli -t -f NAME,TYPE connection show", "netplan-wlan0-Thor:802-11-wireless", nil)
	f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-Thor", "Thor", nil)
	f.set("nmcli connection delete netplan-wlan0-Thor", "boom", errors.New("exit status 1"))
	// Verification: the profile is still present → genuine failure.
	f.set("nmcli -t -f NAME connection show netplan-wlan0-Thor", "netplan-wlan0-Thor", nil)

	m := newTestManager(defaultCfg(), f)
	if err := m.forgetSSID(context.Background(), "Thor"); err == nil {
		t.Error("expected error when delete fails and the profile remains")
	}
}

// forgetScenario drives general-status / device-wifi / profile-list responses
// off whether the active connection has been deleted yet, so a forget-then-poll
// flow sees the device drop offline.
type forgetScenario struct {
	*statefulFake
	mu      sync.Mutex
	deleted bool
}

func (c *forgetScenario) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	if strings.Contains(key, "connection delete netplan-wlan0-Thor") {
		c.mu.Lock()
		c.deleted = true
		c.mu.Unlock()
	}
	c.mu.Lock()
	deleted := c.deleted
	c.mu.Unlock()
	switch {
	case strings.Contains(key, "STATE,CONNECTIVITY general status"):
		if deleted {
			return []byte("disconnected:none"), nil
		}
		return []byte("connected:full"), nil
	case strings.Contains(key, activeWiFiQuery):
		if deleted {
			return []byte(""), nil
		}
		return []byte(activeWiFiReply("Thor", 80, "WPA2", "192.168.1.5")), nil
	case strings.Contains(key, "-f NAME,TYPE connection show"):
		if deleted {
			return []byte("hotspot:802-11-wireless"), nil
		}
		return []byte("netplan-wlan0-Thor:802-11-wireless\nhotspot:802-11-wireless"), nil
	}
	return c.statefulFake.Output(ctx, name, args...)
}

func TestForgetActiveNetworkFastTracksAP(t *testing.T) {
	// Forgetting the connected network with no other known network in range must
	// raise the AP promptly (boot fast-track), not after AP_TIMEOUT_MINUTES.
	synctest.Test(t, func(t *testing.T) {
		c := &forgetScenario{statefulFake: newStatefulFake()}
		c.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-Thor", "Thor", nil)
		c.set("nmcli connection delete netplan-wlan0-Thor", "", nil)
		c.set("nmcli connection show hotspot", "connection.id: hotspot", nil)
		c.set("nmcli connection modify hotspot", "", nil)
		c.set("nmcli device wifi rescan", "", nil)
		c.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list", "", nil)

		m := newTestManager(defaultCfg(), c)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if m.Status().Mode != ModeConnected {
			t.Fatalf("precondition: expected connected, got %q", m.Status().Mode)
		}

		if err := m.Forget(ctx, "Thor"); err != nil {
			t.Fatalf("Forget: %v", err)
		}
		// The fast-track repoll fires after radioSettle, and its scan sleeps another
		// radioSettle, well under the 3-minute AP timeout.
		synctest.Wait()
		time.Sleep(2*radioSettle + 2*time.Second)
		synctest.Wait()

		if m.Status().Mode != ModeAP {
			t.Errorf("expected AP raised promptly after forgetting active network, got %q", m.Status().Mode)
		}
	})
}

func TestScanReturnsParsedNetworks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupConnectedFake(f, "HomeWiFi")
		f.set("nmcli device wifi rescan", "", nil)
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list",
			"HomeWiFi:AA\\:BB\\:CC\\:DD\\:EE\\:FF:Infra:6:130 Mbit/s:80:▂▄▆█:WPA2\nGuestNet:BE\\:EF\\:CA\\:FE\\:00\\:01:Infra:11:54 Mbit/s:45:▂▄__:WPA3", nil)
		// HomeWiFi's saved profile is named after the provisioning tool, not the
		// SSID: Known must be keyed on the resolved SSID, not the connection NAME.
		// "hotspot" is a wifi profile too but is excluded from known networks.
		f.set("nmcli -t -f NAME,TYPE connection show", "netplan-wlan0-HomeWiFi:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-HomeWiFi", "HomeWiFi", nil)
		f.set("nmcli -g 802-11-wireless.hidden connection show netplan-wlan0-HomeWiFi", "no", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		nets, err := m.Scan(ctx)
		if err != nil {
			t.Fatalf("Scan: %v", err)
		}
		if len(nets) != 2 {
			t.Fatalf("got %d networks, want 2", len(nets))
		}
		home := nets[0]
		if home.SSID != "HomeWiFi" || home.Signal != 80 || home.Security != "WPA2" || !home.Known {
			t.Errorf("HomeWiFi should be Known (keyed on resolved SSID): %+v", home)
		}
		guest := nets[1]
		if guest.SSID != "GuestNet" || guest.Security != "WPA3" || guest.Known {
			t.Errorf("GuestNet: %+v", guest)
		}
	})
}

func TestScanMergesSavedHiddenNetworkNotInScan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupConnectedFake(f, "HomeWiFi")
		f.set("nmcli device wifi rescan", "", nil)
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list",
			"HomeWiFi:AA\\:BB\\:CC\\:DD\\:EE\\:FF:Infra:6:130 Mbit/s:80:▂▄▆█:WPA2", nil)
		f.set("nmcli -t -f NAME,TYPE connection show",
			"netplan-wlan0-HomeWiFi:802-11-wireless\nSecretNet:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-HomeWiFi", "HomeWiFi", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show SecretNet", "SecretNet", nil)
		f.set("nmcli -g 802-11-wireless.hidden connection show netplan-wlan0-HomeWiFi", "no", nil)
		f.set("nmcli -g 802-11-wireless.hidden connection show SecretNet", "yes", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		nets, err := m.Scan(ctx)
		if err != nil {
			t.Fatalf("Scan: %v", err)
		}
		var secret *WiFiNetwork
		for i := range nets {
			if nets[i].SSID == "SecretNet" {
				secret = &nets[i]
			}
		}
		if secret == nil {
			t.Fatal("saved hidden network SecretNet should be merged into the list")
		}
		if !secret.Known || !secret.Hidden {
			t.Errorf("SecretNet should be Known+Hidden, got %+v", *secret)
		}
	})
}

func TestScanDoesNotDuplicateHiddenNetworkAlreadyVisible(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupConnectedFake(f, "HomeWiFi")
		f.set("nmcli device wifi rescan", "", nil)
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list",
			"SecretNet:BE\\:EF\\:CA\\:FE\\:00\\:01:Infra:6:130 Mbit/s:60:▂▄▆_:WPA2", nil)
		f.set("nmcli -t -f NAME,TYPE connection show", "SecretNet:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show SecretNet", "SecretNet", nil)
		f.set("nmcli -g 802-11-wireless.hidden connection show SecretNet", "yes", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		nets, err := m.Scan(ctx)
		if err != nil {
			t.Fatalf("Scan: %v", err)
		}
		count := 0
		for _, n := range nets {
			if n.SSID == "SecretNet" {
				count++
				if !n.Known {
					t.Errorf("visible SecretNet should be Known, got %+v", n)
				}
			}
		}
		if count != 1 {
			t.Errorf("SecretNet should appear exactly once, got %d rows", count)
		}
	})
}

// statefulFake wraps fakeCommander and tracks hotspot up/down to answer
// isAPActive queries correctly, avoiding poll-clobber after doConnect/onScanTick.
type statefulFake struct {
	*fakeCommander
	mu       sync.Mutex
	apActive bool
}

func (s *statefulFake) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	s.mu.Lock()
	if strings.Contains(key, "connection up hotspot") {
		s.apActive = true
	} else if strings.Contains(key, "connection down hotspot") {
		s.apActive = false
	}
	ap := s.apActive
	s.mu.Unlock()

	// Override isAPActive query to reflect tracked state.
	if strings.Contains(key, "connection show --active") {
		if ap {
			return []byte("hotspot:wifi:activated"), nil
		}
		return []byte(""), nil
	}
	return s.fakeCommander.Output(ctx, name, args...)
}

func newStatefulFake() *statefulFake {
	return &statefulFake{fakeCommander: newFake()}
}

func setupDisconnectedStateful(f *statefulFake) {
	f.set("nmcli -t -f STATE,CONNECTIVITY general status", "disconnected:none", nil)
	f.set(activeWiFiQuery, "", nil)
	f.set("nmcli connection show hotspot", "connection.id: hotspot", nil)
	f.set("nmcli connection modify hotspot", "", nil)
	f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)
	f.set("nmcli device wifi rescan", "", nil)
	f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list", "", nil)
	f.set("nmcli connection up hotspot", "", nil)
	f.set("nmcli connection down hotspot", "", nil)
}

func TestDoConnectSuccessFromConnected(t *testing.T) {
	// doConnect called directly: no Run(), no poll interference.
	f := newFake()
	f.set("nmcli --wait 30 device wifi connect NewNet password secret", "", nil)
	setActiveWiFi(f, "NewNet", 80, "WPA2", "10.0.0.1")

	m := newTestManager(defaultCfg(), f)
	// Seed a stale failure to prove a subsequent success clears it.
	m.setState(WiFiState{Mode: ModeConnected, SSID: "HomeWiFi", APEnabled: true, LastConnectError: "stale", LastConnectSSID: "Old"})

	m.doConnect(context.Background(), "NewNet", "secret", false)

	// The previous network must be kept (forgetting is an explicit user action).
	if f.called("connection delete HomeWiFi") {
		t.Error("must not delete the previous network's profile on a successful switch")
	}
	s := m.Status()
	if s.Mode != ModeConnected {
		t.Errorf("mode: got %q, want connected", s.Mode)
	}
	if s.SSID != "NewNet" {
		t.Errorf("ssid: got %q, want NewNet", s.SSID)
	}
	if s.LastConnectError != "" || s.LastConnectSSID != "" {
		t.Errorf("connect error should be cleared on success, got %q/%q", s.LastConnectError, s.LastConnectSSID)
	}
}

func TestDoConnectFailureRevertsToPreviousNetwork(t *testing.T) {
	// Wrong password: the attempt fails, NM reverts wlan0 to the previous network,
	// and the state must reflect "connected to HomeWiFi" (not a misleading
	// "disconnected" with a stale IP) while still recording the failure.
	f := newFake()
	f.set("nmcli --wait 30 device wifi connect BadNet password wrong", "", errors.New("activation failed"))
	f.set("nmcli connection delete BadNet", "", nil)
	f.set("nmcli --wait 20 device connect wlan0", "", nil)
	f.set("nmcli -t -f STATE,CONNECTIVITY general status", "connected:full", nil)
	setActiveWiFi(f, "HomeWiFi", 80, "WPA2", "192.168.1.5")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeConnected, SSID: "HomeWiFi", IP: "192.168.1.5", APEnabled: true})

	m.doConnect(context.Background(), "BadNet", "wrong", false)

	if !f.called("connection delete BadNet") {
		t.Error("should delete leftover profile on failure")
	}
	if !f.called("device connect wlan0") {
		t.Error("station fallback (NM autoconnect) should run when a previous network exists")
	}
	s := m.Status()
	if s.Mode != ModeConnected {
		t.Errorf("expected ModeConnected (reverted to previous), got %q", s.Mode)
	}
	if s.SSID != "HomeWiFi" {
		t.Errorf("ssid: got %q, want HomeWiFi", s.SSID)
	}
	if s.IP != "192.168.1.5" {
		t.Errorf("ip: got %q, want 192.168.1.5", s.IP)
	}
	if s.LastConnectError == "" {
		t.Error("LastConnectError should be set even though we reverted to the old network")
	}
	if s.LastConnectSSID != "BadNet" {
		t.Errorf("LastConnectSSID: got %q, want BadNet", s.LastConnectSSID)
	}
}

func TestDoConnectFailurePreviousGoneStaysDisconnected(t *testing.T) {
	// Wrong password AND the previous network is no longer reachable: NM can't
	// reactivate anything, so the state is genuinely disconnected with no stale IP.
	f := newFake()
	f.set("nmcli --wait 30 device wifi connect BadNet password wrong", "", errors.New("activation failed"))
	f.set("nmcli connection delete BadNet", "", nil)
	f.set("nmcli --wait 20 device connect wlan0", "", errors.New("no suitable connection"))
	f.set("nmcli -t -f STATE,CONNECTIVITY general status", "disconnected:none", nil)

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeConnected, SSID: "HomeWiFi", IP: "192.168.1.5", APEnabled: true})

	m.doConnect(context.Background(), "BadNet", "wrong", false)

	s := m.Status()
	if s.Mode != ModeDisconnected {
		t.Errorf("expected ModeDisconnected, got %q", s.Mode)
	}
	if s.IP != "" {
		t.Errorf("stale IP should be cleared when disconnected, got %q", s.IP)
	}
	if s.LastConnectError == "" || s.LastConnectSSID != "BadNet" {
		t.Errorf("failure should be recorded: %q/%q", s.LastConnectError, s.LastConnectSSID)
	}
}

func TestDoConnectFromAPMode(t *testing.T) {
	// doConnect from AP mode involves a time.Sleep(radioSettle); use synctest.
	synctest.Test(t, func(t *testing.T) {
		f := newStatefulFake()
		setupDisconnectedStateful(f)
		f.set("nmcli --wait 30 device wifi connect HomeNet password mypass", "", nil)
		setActiveWiFi(f.fakeCommander, "HomeNet", 80, "WPA2", "192.168.1.10")

		m := newTestManager(defaultCfg(), f)
		m.setState(WiFiState{Mode: ModeAP, SSID: "PictureFrame", APEnabled: true})

		done := make(chan struct{})
		go func() {
			m.doConnect(context.Background(), "HomeNet", "mypass", false)
			close(done)
		}()
		// doConnect sleeps radioSettle after deactivating AP.
		synctest.Wait()
		time.Sleep(radioSettle + time.Second)
		synctest.Wait()
		<-done

		if !f.called("connection down hotspot") {
			t.Error("AP should be torn down before connect attempt")
		}
		s := m.Status()
		if s.Mode != ModeConnected || s.SSID != "HomeNet" {
			t.Errorf("expected connected to HomeNet, got mode=%q ssid=%q", s.Mode, s.SSID)
		}
	})
}

func TestDoConnectFromAPFailureReactivatesAP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newStatefulFake()
		setupDisconnectedStateful(f)
		f.set("nmcli --wait 30 device wifi connect BadNet password x", "", errors.New("failed"))
		f.set("nmcli connection delete BadNet", "", nil)

		m := newTestManager(defaultCfg(), f)
		m.setState(WiFiState{Mode: ModeAP, SSID: "PictureFrame", APEnabled: true})

		done := make(chan struct{})
		go func() {
			m.doConnect(context.Background(), "BadNet", "x", false)
			close(done)
		}()
		synctest.Wait()
		time.Sleep(radioSettle + time.Second)
		synctest.Wait()
		<-done

		if !f.called("connection delete BadNet") {
			t.Error("should clean up leftover profile")
		}
		s := m.Status()
		if s.Mode != ModeAP {
			t.Errorf("should reactivate AP after failed connect; got mode=%q", s.Mode)
		}
	})
}

// onScanTick is driven directly here (manager put into AP mode, then called)
// rather than racing the Run loop through boot + AP-timeout + scan timing, which
// is non-deterministic and would otherwise force the test to skip.

func TestOnScanTickIgnoredOutsideAPMode(t *testing.T) {
	f := newFake()
	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeConnected, SSID: "HomeWiFi"})

	m.onScanTick(context.Background())

	if f.called("connection down hotspot") {
		t.Error("scan tick should be a no-op when not in AP mode")
	}
	if m.Status().Mode != ModeConnected {
		t.Errorf("mode changed: got %q, want Connected", m.Status().Mode)
	}
}

func TestOnScanTickSkippedDuringCooldown(t *testing.T) {
	f := newFake()
	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeAP, SSID: "PictureFrame", APEnabled: true})
	m.apCooldownUntil = time.Now().Add(time.Hour) // freshly raised; still cooling down

	m.onScanTick(context.Background())

	if f.called("connection down hotspot") {
		t.Error("scan tick should not tear down a freshly-raised AP during cooldown")
	}
}

func TestOnScanTickNoKnownNetworkReactivatesAP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		f.set("nmcli connection down hotspot", "", nil)
		f.set("nmcli connection up hotspot", "", nil)
		f.set("nmcli device wifi rescan", "", nil)
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list", "", nil)
		f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)

		m := newTestManager(defaultCfg(), f)
		m.setState(WiFiState{Mode: ModeAP, SSID: "PictureFrame", APEnabled: true})

		m.onScanTick(context.Background())

		if !f.called("connection up hotspot") {
			t.Error("AP should be re-raised when the scan finds no known network")
		}
		if m.Status().Mode != ModeAP {
			t.Errorf("mode: got %q, want AP", m.Status().Mode)
		}
	})
}

func TestOnScanTickScanFailureReactivatesAP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		f.set("nmcli connection down hotspot", "", nil)
		f.set("nmcli connection up hotspot", "", nil)
		f.set("nmcli device wifi rescan", "", nil)
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list", "", errors.New("scan failed"))

		m := newTestManager(defaultCfg(), f)
		m.setState(WiFiState{Mode: ModeAP, SSID: "PictureFrame", APEnabled: true})

		m.onScanTick(context.Background())

		if !f.called("connection up hotspot") {
			t.Error("AP should be re-raised after a scan failure")
		}
		if m.Status().Mode != ModeAP {
			t.Errorf("mode: got %q, want AP", m.Status().Mode)
		}
	})
}

func TestOnScanTickReconnectsToKnownNetwork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		f.set("nmcli connection down hotspot", "", nil)
		f.set("nmcli device wifi rescan", "", nil)
		// A known network (resolved from a netplan-named profile) is back in range.
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list",
			`HomeWiFi:AA\:BB\:CC\:DD\:EE\:FF:Infra:6:130 Mbit/s:80:▂▄▆█:WPA2`, nil)
		f.set("nmcli -t -f NAME,TYPE connection show", "netplan-wlan0-HomeWiFi:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-HomeWiFi", "HomeWiFi", nil)
		f.set("nmcli --wait 30 device wifi connect HomeWiFi", "", nil)
		f.set("nmcli -t -f STATE,CONNECTIVITY general status", "connected:full", nil)
		setActiveWiFi(f, "HomeWiFi", 80, "WPA2", "192.168.1.5")

		m := newTestManager(defaultCfg(), f)
		m.setState(WiFiState{Mode: ModeAP, SSID: "PictureFrame", APEnabled: true})

		m.onScanTick(context.Background())

		s := m.Status()
		if s.Mode != ModeConnected {
			t.Fatalf("mode: got %q, want Connected", s.Mode)
		}
		if s.SSID != "HomeWiFi" || s.IP != "192.168.1.5" {
			t.Errorf("link: got ssid=%q ip=%q, want HomeWiFi / 192.168.1.5", s.SSID, s.IP)
		}
		if f.called("connection up hotspot") {
			t.Error("AP should not be re-raised after a successful reconnect")
		}
	})
}

func TestConnectToFirstKnownSkipsNonKnown(t *testing.T) {
	// connectToFirstKnown is a direct call: no Run() needed.
	f := newFake()
	f.set("nmcli --wait 30 device wifi connect HomeWiFi", "", nil)

	m := newTestManager(defaultCfg(), f)

	nets := []WiFiNetwork{
		{SSID: "GuestNet", Signal: 90, Security: "WPA2", Known: false},
		{SSID: "HomeWiFi", Signal: 80, Security: "WPA2", Known: true},
	}
	err := m.connectToFirstKnown(context.Background(), nets)
	if err != nil {
		t.Errorf("connectToFirstKnown: %v", err)
	}
	if f.called("connect GuestNet") {
		t.Error("should not attempt to connect to unknown network")
	}
	if !f.called("connect HomeWiFi") {
		t.Error("should connect to known network HomeWiFi")
	}
}

func TestConnectToFirstKnownSkipsHidden(t *testing.T) {
	// A merged out-of-range hidden network is Known; the reconnect path must skip it
	// (a plain connect can't reach it and would delete the profile on failure).
	f := newFake()

	m := newTestManager(defaultCfg(), f)

	nets := []WiFiNetwork{
		{SSID: "SecretNet", Known: true, Hidden: true},
	}
	err := m.connectToFirstKnown(context.Background(), nets)
	if err == nil {
		t.Error("expected error: a hidden network is not reconnectable here")
	}
	if f.called("connect SecretNet") {
		t.Error("must not attempt a plain connect to a hidden network")
	}
	if f.called("connection delete SecretNet") {
		t.Error("must not delete the saved hidden profile")
	}
}

func TestConnectToFirstKnownAllFail(t *testing.T) {
	f := newFake()
	f.set("nmcli --wait 30 device wifi connect Net1", "", errors.New("failed"))
	f.set("nmcli connection delete Net1", "", nil)

	m := newTestManager(defaultCfg(), f)

	nets := []WiFiNetwork{
		{SSID: "Net1", Signal: 60, Security: "WPA2", Known: true},
	}
	err := m.connectToFirstKnown(context.Background(), nets)
	if err == nil {
		t.Error("expected error when all known networks fail")
	}
}

func TestForgetContextCancelled(t *testing.T) {
	m := newTestManager(defaultCfg(), newFake())
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately
	err := m.Forget(ctx, "SomeNet")
	if err == nil {
		t.Error("expected error on cancelled context")
	}
}

func TestScanContextCancelled(t *testing.T) {
	m := newTestManager(defaultCfg(), newFake())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := m.Scan(ctx)
	if err == nil {
		t.Error("expected error on cancelled context")
	}
}

func TestConfigureContextCancelled(t *testing.T) {
	m := newTestManager(defaultCfg(), newFake())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := m.Configure(ctx, true, "PF", nil)
	if err == nil {
		t.Error("expected error on cancelled context")
	}
}

func TestConfigureDisablesTeardownAP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupDisconnectedFake(f)
		f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)
		f.set("nmcli connection up hotspot", "", nil)
		f.set("nmcli connection down hotspot", "", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		// Start in AP mode (boot fast-track).
		if m.Status().Mode != ModeAP {
			t.Skip("not in AP mode, fast-track did not fire, test not applicable")
		}

		if err := m.Configure(ctx, false, "", nil); err != nil {
			t.Fatalf("Configure: %v", err)
		}
		if m.Status().APEnabled {
			t.Error("ap_enabled should be false after disabling")
		}
	})
}

func TestConfigureKeepsExistingPasswordWhenOmitted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupDisconnectedFake(f)
		f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)
		f.set("nmcli connection up hotspot", "", nil)
		f.set("nmcli connection modify hotspot", "", nil)

		cfg := defaultCfg()
		cfg.APPassword = "secret-pass"
		m := newTestManager(cfg, f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		// Rename the hotspot without supplying a password.
		if err := m.Configure(ctx, true, "NewName", nil); err != nil {
			t.Fatalf("Configure: %v", err)
		}
		s := m.Status()
		if !s.APHasPassword {
			t.Error("omitting the password should preserve the stored key")
		}
		if s.APSSID != "NewName" {
			t.Errorf("APSSID = %q, want NewName", s.APSSID)
		}
		if !f.called("wifi-sec.psk secret-pass") {
			t.Error("expected the preserved password to be written to the NM profile")
		}
		if !f.called("wifi-sec.pmf 1") {
			t.Error("expected PMF to be disabled (brcmfmac AP mode can't do 802.11w)")
		}
	})
}

func TestConfigureClearsPasswordWhenEmptyProvided(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupDisconnectedFake(f)
		f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil)
		f.set("nmcli connection up hotspot", "", nil)
		f.set("nmcli connection modify hotspot", "", nil)

		cfg := defaultCfg()
		cfg.APPassword = "secret-pass"
		m := newTestManager(cfg, f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		// Explicit empty password downgrades to an open AP.
		if err := m.Configure(ctx, true, "OpenAP", new("")); err != nil {
			t.Fatalf("Configure: %v", err)
		}
		if m.Status().APHasPassword {
			t.Error("an explicit empty password should clear the stored key")
		}
		if !f.called("remove 802-11-wireless-security") {
			t.Error("expected the security section to be removed for an open AP")
		}
	})
}

func TestQueryActiveWiFi(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  activeLink
	}{
		{
			name: "fields grouped by kind",
			lines: []string{
				"GENERAL.DEVICE:wlan0", "IP4.ADDRESS[1]:192.168.1.5/24", "IP4.ADDRESS[2]:10.0.0.9/24",
				"AP[1].IN-USE: ", "AP[2].IN-USE:*", "AP[12].IN-USE: ",
				"AP[1].SSID-HEX:4E65696768626F72", "AP[2].SSID-HEX:486F6D6557694669", "AP[12].SSID-HEX:4F74686572",
				"AP[1].SIGNAL:90", "AP[2].SIGNAL:80", "AP[12].SIGNAL:10",
				"AP[1].SECURITY:WPA3", "AP[2].SECURITY:WPA2 WPA3", "AP[12].SECURITY:",
				"", "GENERAL.DEVICE:eth0", "IP4.ADDRESS[1]:192.168.1.42/24",
			},
			want: activeLink{ssid: "HomeWiFi", ip: "192.168.1.5", signal: 80, security: "WPA2 WPA3"},
		},
		{
			name: "fields grouped by network",
			lines: []string{
				"GENERAL.DEVICE:wlan0", "IP4.ADDRESS[1]:192.168.1.5/24",
				"AP[1].IN-USE:*", "AP[1].SSID-HEX:486F6D6557694669", "AP[1].SIGNAL:80", "AP[1].SECURITY:WPA2",
				"AP[2].IN-USE: ", "AP[2].SSID-HEX:4E65696768626F72", "AP[2].SIGNAL:60", "AP[2].SECURITY:WPA3",
			},
			want: activeLink{ssid: "HomeWiFi", ip: "192.168.1.5", signal: 80, security: "WPA2"},
		},
		{
			name: "link on the second adapter",
			lines: []string{
				"GENERAL.DEVICE:eth0", "IP4.ADDRESS[1]:192.168.1.42/24", "",
				"GENERAL.DEVICE:wlan0", "AP[1].IN-USE: ", "AP[1].SSID-HEX:4E65696768626F72", "",
				"GENERAL.DEVICE:wlan1", "IP4.ADDRESS[1]:10.0.0.2/24",
				"AP[1].IN-USE:*", "AP[1].SSID-HEX:486F6D6557694669", "AP[1].SIGNAL:70", "AP[1].SECURITY:WPA2",
			},
			want: activeLink{ssid: "HomeWiFi", ip: "10.0.0.2", signal: 70, security: "WPA2"},
		},
		{
			name:  "separators and line breaks in the name",
			lines: []string{"GENERAL.DEVICE:wlan0", "AP[1].IN-USE:*", "AP[1].SSID-HEX:" + hex.EncodeToString([]byte("Cafe: 2\\4\n\nAP[2].IN-USE:*")), "AP[1].SIGNAL:50"},
			want:  activeLink{ssid: "Cafe: 2\\4\n\nAP[2].IN-USE:*", signal: 50},
		},
		{
			name:  "none in use",
			lines: []string{"GENERAL.DEVICE:wlan0", "IP4.ADDRESS[1]:192.168.1.5/24", "AP[1].IN-USE: ", "AP[1].SSID-HEX:4E65696768626F72"},
		},
		{
			name:  "blank name",
			lines: []string{"GENERAL.DEVICE:wlan0", "AP[1].IN-USE:*", "AP[1].SSID-HEX:"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake()
			f.set(activeWiFiQuery, strings.Join(tt.lines, "\n")+"\n", nil)
			got, err := newTestManager(defaultCfg(), f).queryActiveWiFi(context.Background())
			if err != nil {
				t.Fatalf("queryActiveWiFi: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestQueryActiveWiFiError(t *testing.T) {
	f := newFake()
	f.set(activeWiFiQuery, "", errors.New("nmcli busy"))
	if _, err := newTestManager(defaultCfg(), f).queryActiveWiFi(context.Background()); err == nil {
		t.Error("want the nmcli error")
	}
}

func TestPollNeverScans(t *testing.T) {
	for name, setup := range map[string]func(*fakeCommander){
		"wifi":     func(f *fakeCommander) { setupConnectedFake(f, "HomeWiFi") },
		"ethernet": setupEthernetFake,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			setup(f)
			newTestManager(defaultCfg(), f).onPoll(context.Background())
			for _, c := range f.calls {
				if strings.Contains(c, "device wifi") && !strings.Contains(c, "--rescan no") {
					t.Errorf("%q makes nmcli scan when its list is older than 30s", c)
				}
			}
		})
	}
}

func TestWiFiInterfaceDetectsNonWlan0(t *testing.T) {
	f := newFake()
	f.set("nmcli -t -f DEVICE,TYPE device status", "lo:loopback\nwlan1:wifi\neth0:ethernet", nil)
	m := newTestManager(defaultCfg(), f)
	if got := m.wifiInterface(context.Background()); got != "wlan1" {
		t.Errorf("wifiInterface = %q, want wlan1", got)
	}
	// Second call is served from the cache, not re-queried.
	if got := m.wifiInterface(context.Background()); got != "wlan1" {
		t.Errorf("cached wifiInterface = %q, want wlan1", got)
	}
}

func TestWiFiInterfaceFallsBackToWlan0(t *testing.T) {
	f := newFake()
	f.set("nmcli -t -f DEVICE,TYPE device status", "", errors.New("nm down"))
	m := newTestManager(defaultCfg(), f)
	if got := m.wifiInterface(context.Background()); got != "wlan0" {
		t.Errorf("wifiInterface fallback = %q, want wlan0", got)
	}
}

// The AP raise must wait out the full configured timeout, not fire early.
func TestRunAPTimeoutCountsConfiguredMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		cfg := defaultCfg()
		cfg.APTimeoutMinutes = 2

		setupDisconnectedFake(f)
		// A known network is in range, so the boot fast-track declines and the
		// countdown path is exercised instead.
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list",
			`HomeWiFi:AA\:BB\:CC\:DD\:EE\:FF:Infra:6:130 Mbit/s:80:▂▄▆█:WPA2`, nil)
		f.set("nmcli -t -f NAME,TYPE connection show", "HomeWiFi:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show HomeWiFi", "HomeWiFi", nil)
		f.set("nmcli connection up hotspot", "", nil)

		m := newTestManager(cfg, f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)

		time.Sleep(65 * time.Second) // half-way: countdown armed, not elapsed
		synctest.Wait()
		// Assert on the nmcli call, not just Mode: a premature raise would be
		// masked by the next poll demoting state again.
		if f.called("connection up hotspot") {
			t.Fatal("AP raised before the configured timeout")
		}
		time.Sleep(90 * time.Second) // past the deadline + next poll
		synctest.Wait()
		if !f.called("connection up hotspot") {
			t.Fatal("AP not raised after the timeout")
		}
		if s := m.Status(); s.Mode != ModeAP {
			t.Fatalf("after the timeout: mode %q, want %q", s.Mode, ModeAP)
		}
	})
}

// A hotspot already active in NM (e.g. raised before a backend restart) must be
// recognized as AP mode from the active-connection list.
func TestRunDetectsExternallyActiveHotspot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupDisconnectedFake(f)
		f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "hotspot:wifi:activated", nil)
		// A known network in range keeps the boot fast-track from raising the AP
		// itself: ModeAP must come from detecting the active hotspot row.
		f.set("nmcli -t -f SSID,BSSID,MODE,CHAN,RATE,SIGNAL,BARS,SECURITY device wifi list",
			`HomeWiFi:AA\:BB\:CC\:DD\:EE\:FF:Infra:6:130 Mbit/s:80:▂▄▆█:WPA2`, nil)
		f.set("nmcli -t -f NAME,TYPE connection show", "HomeWiFi:802-11-wireless\nhotspot:802-11-wireless", nil)
		f.set("nmcli -g 802-11-wireless.ssid connection show HomeWiFi", "HomeWiFi", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if s := m.Status(); s.Mode != ModeAP {
			t.Fatalf("active hotspot not detected: mode %q", s.Mode)
		}
		if !f.called("wifi.ssid PictureFrame") {
			t.Error("boot reconcile should sync the configured SSID into the hotspot profile")
		}
	})
}

func TestConfigureReflectsAPEnabled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupConnectedFake(f, "HomeWiFi")
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if err := m.Configure(ctx, true, "NewName", nil); err != nil {
			t.Fatalf("Configure enable: %v", err)
		}
		if s := m.Status(); !s.APEnabled || s.APSSID != "NewName" {
			t.Fatalf("after enable: %+v", s)
		}
		if err := m.Configure(ctx, false, "NewName", nil); err != nil {
			t.Fatalf("Configure disable: %v", err)
		}
		if s := m.Status(); s.APEnabled {
			t.Fatal("APEnabled still true after disable")
		}
	})
}

func TestDoConnectHiddenCreatesHiddenProfile(t *testing.T) {
	f := newFake()
	f.set("nmcli connection add type wifi con-name SecretNet", "", nil)
	f.set("nmcli --wait 30 connection up SecretNet", "", nil)
	setActiveWiFi(f, "SecretNet", 70, "WPA2", "10.0.0.2")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeConnected, SSID: "HomeWiFi"})

	m.doConnect(context.Background(), "SecretNet", "secret", true)

	// device wifi connect can't probe a non-broadcasting SSID; a hidden join must
	// build a hidden=yes profile and bring it up instead.
	if f.called("device wifi connect SecretNet") {
		t.Error("hidden connect must not use `device wifi connect`")
	}
	if !f.called("connection add type wifi con-name SecretNet") {
		t.Error("hidden connect must create a profile for the SSID")
	}
	if !f.called("802-11-wireless.hidden yes") {
		t.Error("hidden profile must set 802-11-wireless.hidden yes")
	}
	if !f.called("wifi-sec.psk secret") {
		t.Error("hidden profile must carry the passphrase")
	}
	if !f.called("connection up SecretNet") {
		t.Error("hidden connect must bring the profile up")
	}
	if s := m.Status(); s.Mode != ModeConnected || s.SSID != "SecretNet" {
		t.Errorf("state after hidden connect: %+v", s)
	}
}

func TestDoConnectNonHiddenOmitsHiddenFlag(t *testing.T) {
	f := newFake()
	f.set("nmcli --wait 30 device wifi connect PlainNet password pw", "", nil)
	setActiveWiFi(f, "PlainNet", 70, "WPA2", "10.0.0.3")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeConnected, SSID: "HomeWiFi"})

	m.doConnect(context.Background(), "PlainNet", "pw", false)

	if !f.called("device wifi connect PlainNet password pw") {
		t.Error("non-hidden connect command not issued")
	}
	if f.called("hidden yes") {
		t.Error("non-hidden connect must not append 'hidden yes'")
	}
}

func TestDoConnectPasswordDeletesStaleProfileFirst(t *testing.T) {
	// nmcli's `device wifi connect ... password` errors on a pre-existing profile
	// for the SSID, so a password (re-)join must delete any stale one first.
	f := newFake()
	f.set("nmcli -t -f NAME,TYPE connection show", "PlainNet:802-11-wireless\nhotspot:802-11-wireless", nil)
	f.set("nmcli -g 802-11-wireless.ssid connection show PlainNet", "PlainNet", nil)
	f.set("nmcli -g 802-11-wireless.hidden connection show PlainNet", "no", nil)
	f.set("nmcli connection delete PlainNet", "", nil)
	f.set("nmcli --wait 30 device wifi connect PlainNet password pw", "", nil)
	setActiveWiFi(f, "PlainNet", 70, "WPA2", "10.0.0.4")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeConnected, SSID: "HomeWiFi"})

	m.doConnect(context.Background(), "PlainNet", "pw", false)

	if !f.calledBefore("connection delete PlainNet", "device wifi connect PlainNet") {
		t.Error("a password connect must delete any stale profile before connecting")
	}
}

func TestDoConnectPasswordDeletesRenamedProfileBySSID(t *testing.T) {
	// rpi-imager names the wifi profile "preconfigured", not the SSID. A password
	// connect must resolve it by SSID and delete it, else the connect chokes on it.
	f := newFake()
	f.set("nmcli -t -f NAME,TYPE connection show", "preconfigured:802-11-wireless\nhotspot:802-11-wireless", nil)
	f.set("nmcli -g 802-11-wireless.ssid connection show preconfigured", "Thor", nil)
	f.set("nmcli -g 802-11-wireless.hidden connection show preconfigured", "no", nil)
	f.set("nmcli connection delete preconfigured", "", nil)
	f.set("nmcli --wait 30 device wifi connect Thor password pw", "", nil)
	setActiveWiFi(f, "Thor", 70, "WPA2", "10.0.0.7")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeDisconnected})

	m.doConnect(context.Background(), "Thor", "pw", false)

	if !f.called("connection delete preconfigured") {
		t.Error("must delete the rpi-imager 'preconfigured' profile resolved by SSID")
	}
	if f.called("connection delete Thor") {
		t.Error("must not blind-delete a profile literally named after the SSID")
	}
}

func TestDoConnectNoPasswordKeepsStaleProfile(t *testing.T) {
	// A one-click reconnect (no password) reuses the saved profile and its key, so it
	// must not delete it.
	f := newFake()
	f.set("nmcli --wait 30 device wifi connect HomeWiFi", "", nil)
	setActiveWiFi(f, "HomeWiFi", 70, "WPA2", "10.0.0.6")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeDisconnected})

	m.doConnect(context.Background(), "HomeWiFi", "", false)

	if f.called("connection delete HomeWiFi") {
		t.Error("a no-password reconnect must not delete the saved profile")
	}
}

func TestDoConnectHiddenReconnectUsesSavedProfile(t *testing.T) {
	// Reconnecting a saved hidden network (no password) must bring the existing
	// profile up by its resolved NM name, not delete-and-recreate it without the key.
	f := newFake()
	// Saved profile named by a provisioning tool, not the SSID.
	f.set("nmcli -t -f NAME,TYPE connection show", "netplan-wlan0-SecretNet:802-11-wireless\nhotspot:802-11-wireless", nil)
	f.set("nmcli -g 802-11-wireless.ssid connection show netplan-wlan0-SecretNet", "SecretNet", nil)
	f.set("nmcli -g 802-11-wireless.hidden connection show netplan-wlan0-SecretNet", "yes", nil)
	f.set("nmcli --wait 30 connection up netplan-wlan0-SecretNet", "", nil)
	setActiveWiFi(f, "SecretNet", 70, "WPA2", "10.0.0.5")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeDisconnected})

	m.doConnect(context.Background(), "SecretNet", "", true)

	if !f.called("connection up netplan-wlan0-SecretNet") {
		t.Error("hidden reconnect must bring the saved profile up by its resolved name")
	}
	if f.called("connection add") {
		t.Error("hidden reconnect must not recreate the profile")
	}
	if f.called("connection delete") {
		t.Error("hidden reconnect must not delete the saved profile")
	}
}

func TestDoConnectOpenHiddenJoinCreatesProfile(t *testing.T) {
	// Joining an open hidden network (hidden, empty password, no saved profile) must
	// build an open hidden=yes profile and bring it up.
	f := newFake()
	f.set("nmcli -t -f NAME,TYPE connection show", "hotspot:802-11-wireless", nil) // no profile for the SSID
	f.set("nmcli connection add type wifi con-name OpenHidden", "", nil)
	f.set("nmcli --wait 30 connection up OpenHidden", "", nil)
	setActiveWiFi(f, "OpenHidden", 70, "", "10.0.0.8")

	m := newTestManager(defaultCfg(), f)
	m.setState(WiFiState{Mode: ModeDisconnected})

	m.doConnect(context.Background(), "OpenHidden", "", true)

	if !f.called("connection add type wifi con-name OpenHidden") {
		t.Error("open hidden join must create a profile")
	}
	if !f.called("802-11-wireless.hidden yes") {
		t.Error("open hidden join profile must set hidden yes")
	}
	if f.called("wifi-sec") {
		t.Error("open hidden join must not set any security")
	}
	if !f.called("connection up OpenHidden") {
		t.Error("open hidden join must bring the new profile up")
	}
}

// Disabling the AP while it is the active link must tear the hotspot down.
func TestConfigureDisableTearsDownActiveAP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupDisconnectedFake(f)
		f.set("nmcli connection up hotspot", "", nil)
		f.set("nmcli connection down hotspot", "", nil)

		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t) // no known networks → boot fast-track raises the AP

		if s := m.Status(); s.Mode != ModeAP {
			t.Fatalf("precondition: mode %q, want %q", s.Mode, ModeAP)
		}
		if err := m.Configure(ctx, false, "PictureFrame", nil); err != nil {
			t.Fatalf("Configure: %v", err)
		}
		if !f.called("connection down hotspot") {
			t.Error("disabling the AP while active must deactivate the hotspot")
		}
		if s := m.Status(); s.Mode != ModeDisconnected {
			t.Errorf("after teardown: mode %q, want %q", s.Mode, ModeDisconnected)
		}
	})
}

func setupEthernetFake(f *fakeCommander) {
	f.set("nmcli -t -f STATE,CONNECTIVITY general status", "connected:full", nil)
	f.set(activeWiFiQuery, "", nil)
	f.set("nmcli -t -f ACTIVE device wifi", "no\nno", nil)
	f.set("nmcli -t -f NAME,TYPE,STATE connection show --active", "hotspot:wifi:deactivated", nil)
	f.set("nmcli connection show hotspot", "connection.id: hotspot", nil)
	f.set("nmcli connection modify hotspot", "", nil)
	f.set("nmcli -t -f DEVICE,TYPE,STATE device status",
		"eth0:ethernet:connected\nwlan0:wifi:disconnected\nlo:loopback:unmanaged", nil)
	f.set("nmcli -t -f IP4.ADDRESS device show eth0", "IP4.ADDRESS[1]:192.168.1.42/24", nil)
}

func TestRunEthernetOnBoot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupEthernetFake(f)
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		s := m.Status()
		if s.Mode != ModeEthernet {
			t.Errorf("mode: got %q, want %q", s.Mode, ModeEthernet)
		}
		if s.IP != "192.168.1.42" {
			t.Errorf("ip: got %q, want 192.168.1.42", s.IP)
		}
		if s.SSID != "" || s.Signal != 0 || s.Security != "" {
			t.Errorf("wifi fields should be empty on ethernet: %+v", s)
		}
	})
}

func TestRunEthernetIPUnresolvedShowsNoIP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupEthernetFake(f)
		f.set("nmcli -t -f DEVICE,TYPE,STATE device status",
			"wlan0:wifi:disconnected\nlo:loopback:unmanaged", nil)
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		s := m.Status()
		if s.Mode != ModeEthernet {
			t.Errorf("mode: got %q, want ethernet", s.Mode)
		}
		if s.IP != "" {
			t.Errorf("ip: got %q, want empty", s.IP)
		}
	})
}

func TestRunEthernetStateVariantTolerated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupEthernetFake(f)
		f.set("nmcli -t -f DEVICE,TYPE,STATE device status",
			"eth0:ethernet:connected (externally)\nlo:loopback:unmanaged", nil)
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if s := m.Status(); s.Mode != ModeEthernet || s.IP != "192.168.1.42" {
			t.Errorf("state = %+v, want ethernet with IP 192.168.1.42", s)
		}
	})
}

func TestEthernetClearsStaleSSID(t *testing.T) {
	f := newFake()
	setupEthernetFake(f)
	m := newTestManager(defaultCfg(), f)
	m.booted = true
	m.setState(WiFiState{Mode: ModeConnected, SSID: "OldWiFi", Signal: 70, Security: "WPA2"})

	m.onPoll(context.Background())

	s := m.Status()
	if s.Mode != ModeEthernet {
		t.Errorf("mode: got %q, want ethernet", s.Mode)
	}
	if s.SSID != "" {
		t.Errorf("stale ssid not cleared: got %q", s.SSID)
	}
}

func TestDualHomedWiFiWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupEthernetFake(f)
		setActiveWiFi(f, "HomeWiFi", 80, "WPA2", "192.168.1.5")
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		s := m.Status()
		if s.Mode != ModeConnected || s.SSID != "HomeWiFi" {
			t.Errorf("dual-homed should show WiFi: mode=%q ssid=%q", s.Mode, s.SSID)
		}
		if f.called("DEVICE,TYPE,STATE device status") {
			t.Error("wired path should not run when a WiFi link is active")
		}
	})
}

func TestConnectedHiddenSSIDNotMisclassified(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupEthernetFake(f)
		setActiveWiFi(f, "", 80, "WPA2", "192.168.1.5")
		f.set("nmcli -t -f ACTIVE device wifi", "yes\nno", nil)
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if s := m.Status(); s.Mode != ModeConnected {
			t.Errorf("hidden-SSID station must stay connected, got %q", s.Mode)
		}
	})
}

func TestStationQueryErrorNotMisclassified(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		setupEthernetFake(f)
		f.set("nmcli -t -f ACTIVE device wifi", "", errors.New("nmcli busy"))
		m := newTestManager(defaultCfg(), f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.Run(ctx)
		bootWait(t)

		if s := m.Status(); s.Mode == ModeEthernet {
			t.Error("must not classify ethernet when the station query errors")
		}
	})
}

func TestFirstIP4(t *testing.T) {
	if got := firstIP4([]byte("IP4.ADDRESS[1]:10.0.0.9/24")); got != "10.0.0.9" {
		t.Errorf("got %q, want 10.0.0.9", got)
	}
	if got := firstIP4([]byte("GENERAL.STATE:100")); got != "" {
		t.Errorf("got %q, want empty (no IP4.ADDRESS line)", got)
	}
	if got := firstIP4(nil); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestWiredIP(t *testing.T) {
	f := newFake()
	f.set("nmcli -t -f DEVICE,TYPE,STATE device status", "", errors.New("boom"))
	if got := newTestManager(defaultCfg(), f).wiredIP(context.Background()); got != "" {
		t.Errorf("device-status error: got %q, want empty", got)
	}
	f2 := newFake()
	f2.set("nmcli -t -f DEVICE,TYPE,STATE device status", "eth0:ethernet:connected", nil)
	f2.set("nmcli -t -f IP4.ADDRESS device show eth0", "", errors.New("boom"))
	if got := newTestManager(defaultCfg(), f2).wiredIP(context.Background()); got != "" {
		t.Errorf("device-show error: got %q, want empty", got)
	}
	f3 := newFake()
	f3.set("nmcli -t -f DEVICE,TYPE,STATE device status", "bad\neth0:ethernet:connected", nil)
	f3.set("nmcli -t -f IP4.ADDRESS device show eth0", "GENERAL.STATE:100", nil)
	if got := newTestManager(defaultCfg(), f3).wiredIP(context.Background()); got != "" {
		t.Errorf("no IP4 line: got %q, want empty", got)
	}
}

func TestHiddenFallbackClearsStaleIP(t *testing.T) {
	f := newFake()
	setupEthernetFake(f)
	f.set("nmcli -t -f ACTIVE device wifi", "yes\nno", nil)
	m := newTestManager(defaultCfg(), f)
	m.booted = true
	m.setState(WiFiState{Mode: ModeConnected, SSID: "Home", IP: "192.168.1.5", Signal: 70, Security: "WPA2"})

	m.onPoll(context.Background())

	s := m.Status()
	if s.Mode != ModeConnected {
		t.Errorf("mode: got %q, want connected", s.Mode)
	}
	if s.SSID != "" || s.IP != "" {
		t.Errorf("stale fields not cleared: ssid=%q ip=%q", s.SSID, s.IP)
	}
}
