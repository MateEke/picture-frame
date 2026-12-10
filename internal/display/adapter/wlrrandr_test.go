package adapter

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// installShim puts a fake wlr-randr on PATH: logs argv per call, prints
// queryOutput for no-arg queries, and fails calls with args once failApply ran.
func installShim(t *testing.T, queryOutput string) (argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args.log")
	queryFile := filepath.Join(dir, "query.txt")
	if err := os.WriteFile(queryFile, []byte(queryOutput), 0600); err != nil {
		t.Fatal(err)
	}
	failFile := filepath.Join(dir, "fail")
	script := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %q\n[ $# -eq 0 ] && cat %q\n[ $# -eq 0 ] || [ ! -e %q ] || exit 1\nexit 0\n", argsFile, queryFile, failFile)
	if err := os.WriteFile(filepath.Join(dir, "wlr-randr"), []byte(script), 0o700); err != nil { //nolint:gosec
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsFile
}

func shimCalls(t *testing.T, argsFile string) []string {
	t.Helper()
	data, err := os.ReadFile(argsFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	// Trailing newline only: a no-arg query logs an empty line that must survive.
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func failApply(t *testing.T, argsFile string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(filepath.Dir(argsFile), "fail"), nil, 0600); err != nil {
		t.Fatal(err)
	}
}

const queryNormal = `HDMI-A-1 "Mock Panel"
  Enabled: yes
  Modes:
    1920x1080 px, 60.000000 Hz (preferred, current)
  Position: 0,0
  Transform: normal
  Scale: 1.000000
`

const query90 = `HDMI-A-1 "Mock Panel"
  Enabled: yes
  Transform: 90
`

const queryWithPhantom = `HDMI-A-1 "Mock Panel"
  Enabled: yes
  Transform: normal
DSI-1 "Unknown"
  Enabled: yes
  Transform: normal
`

// attachedHDMI is a sysfs tree with a real panel on HDMI-A-1.
var attachedHDMI = fstest.MapFS{
	"card0-HDMI-A-1/status": {Data: []byte("connected\n")},
	"card0-HDMI-A-1/edid":   {Data: []byte{0x00, 0xff}},
}

func newTestRotator(t *testing.T, desired int) (r *WlrRandr, runtimeDir string) {
	t.Helper()
	runtimeDir = t.TempDir()
	r = NewWlrRandr("HDMI-A-1", desired, runtimeDir, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	r.drm = attachedHDMI
	return r, runtimeDir
}

func captureLog(r *WlrRandr) *bytes.Buffer {
	var buf bytes.Buffer
	r.log = slog.New(slog.NewTextHandler(&buf, nil))
	return &buf
}

// isQuery reports whether a logged shim call was the no-arg listing query.
func isQuery(call string) bool { return strings.TrimSpace(call) == "" }

func TestWlrRandrSetInvokesTransform(t *testing.T) {
	argsFile := installShim(t, queryNormal)
	r, runtimeDir := newTestRotator(t, 0)

	if err := r.Set(context.Background(), 90); err != nil {
		t.Fatalf("Set: %v", err)
	}
	calls := shimCalls(t, argsFile)
	if len(calls) != 2 || !isQuery(calls[0]) || calls[1] != "--output HDMI-A-1 --transform 90" {
		t.Errorf("calls = %q, want [query, '--output HDMI-A-1 --transform 90']", calls)
	}
	intent, err := os.ReadFile(filepath.Join(runtimeDir, "rotation"))
	if err != nil || string(intent) != "90" {
		t.Errorf("rotation intent = %q, %v; want \"90\"", intent, err)
	}
}

func TestWlrRandrSetMapsZeroToNormal(t *testing.T) {
	argsFile := installShim(t, query90)
	r, _ := newTestRotator(t, 90)

	if err := r.Set(context.Background(), 0); err != nil {
		t.Fatalf("Set: %v", err)
	}
	calls := shimCalls(t, argsFile)
	if len(calls) != 2 || calls[1] != "--output HDMI-A-1 --transform normal" {
		t.Errorf("calls = %q, want [query, '--output HDMI-A-1 --transform normal']", calls)
	}
}

func TestWlrRandrSetRejectsInvalidDegrees(t *testing.T) {
	installShim(t, queryNormal)
	r, _ := newTestRotator(t, 0)
	if err := r.Set(context.Background(), 45); err == nil {
		t.Fatal("expected error for 45 degrees")
	}
}

func TestWlrRandrSetSkipsWhenAlreadyApplied(t *testing.T) {
	argsFile := installShim(t, queryNormal)
	r, _ := newTestRotator(t, 0)

	if err := r.Set(context.Background(), 90); err != nil {
		t.Fatal(err)
	}
	if err := r.Set(context.Background(), 90); err != nil {
		t.Fatal(err)
	}
	if calls := shimCalls(t, argsFile); len(calls) != 2 {
		t.Errorf("got %d exec calls, want 2 (second Set is a no-op)", len(calls))
	}
}

func TestWlrRandrSetRetriesAfterMissingOutput(t *testing.T) {
	argsFile := installShim(t, `DSI-1 "Unknown"
  Enabled: yes
  Transform: normal
`)
	r, _ := newTestRotator(t, 0)

	if err := r.Set(context.Background(), 90); err == nil || !strings.Contains(err.Error(), "not in wlr-randr listing") {
		t.Fatalf("Set err = %v, want missing-output error", err)
	}
	if err := r.Set(context.Background(), 90); err == nil {
		t.Fatal("second Set should retry and fail again, not skip")
	}
	if calls := shimCalls(t, argsFile); len(calls) != 2 || !isQuery(calls[0]) || !isQuery(calls[1]) {
		t.Errorf("calls = %q, want two queries and no apply", calls)
	}
}

func TestWlrRandrSetReportsApplyFailure(t *testing.T) {
	argsFile := installShim(t, queryNormal)
	failApply(t, argsFile)
	r, _ := newTestRotator(t, 0)

	if err := r.Set(context.Background(), 90); err == nil || !strings.Contains(err.Error(), "--transform 90") {
		t.Fatalf("Set err = %v, want apply failure naming the args", err)
	}
	if err := r.Set(context.Background(), 90); err == nil {
		t.Fatal("second Set should retry after a failed apply")
	}
}

func TestWlrRandrReconcileAppliesOnDrift(t *testing.T) {
	argsFile := installShim(t, queryNormal)
	r, _ := newTestRotator(t, 90)

	r.Reconcile(context.Background())
	calls := shimCalls(t, argsFile)
	want := "--output HDMI-A-1 --transform 90"
	if len(calls) != 2 || !isQuery(calls[0]) || calls[1] != want {
		t.Errorf("calls = %q, want [query, %q]", calls, want)
	}
}

func TestWlrRandrReconcileSkipsWhenUnsupported(t *testing.T) {
	argsFile := installShim(t, queryNormal)
	r, _ := newTestRotator(t, 90)

	t.Setenv("PATH", t.TempDir()) // wlr-randr gone
	r.Reconcile(context.Background())
	if calls := shimCalls(t, argsFile); len(calls) != 0 {
		t.Errorf("calls = %q, want none when unsupported", calls)
	}
}

func TestWlrRandrReconcileNoopWithoutDrift(t *testing.T) {
	argsFile := installShim(t, query90)
	r, _ := newTestRotator(t, 90)
	logs := captureLog(r)

	r.Reconcile(context.Background())
	calls := shimCalls(t, argsFile)
	if len(calls) != 1 || !isQuery(calls[0]) {
		t.Errorf("calls = %q, want only the query", calls)
	}
	if logs.Len() > 0 {
		t.Errorf("unexpected log: %s", logs)
	}
}

func TestWlrRandrReconcileWarnsOnFailure(t *testing.T) {
	failApply(t, installShim(t, queryNormal))
	r, _ := newTestRotator(t, 90)
	logs := captureLog(r)

	r.Reconcile(context.Background())
	if !strings.Contains(logs.String(), "reconcile failed") {
		t.Errorf("log = %q, want a reconcile warning", logs)
	}
}

func TestWlrRandrReconcileSwitchesOffOtherOutputs(t *testing.T) {
	argsFile := installShim(t, queryWithPhantom)
	r, _ := newTestRotator(t, 0)

	r.Reconcile(context.Background())
	calls := shimCalls(t, argsFile)
	if len(calls) != 2 || calls[1] != "--output DSI-1 --off" {
		t.Errorf("calls = %q, want [query, '--output DSI-1 --off']", calls)
	}
}

func TestWlrRandrReconcileKeepsOthersWhenTargetNotAttached(t *testing.T) {
	argsFile := installShim(t, queryWithPhantom)
	r, _ := newTestRotator(t, 0)
	r.drm = fstest.MapFS{"card0-HDMI-A-1/status": {Data: []byte("connected\n")}}

	r.Reconcile(context.Background())
	if calls := shimCalls(t, argsFile); len(calls) != 1 {
		t.Errorf("calls = %q, want only the query: a forced HDMI target must not blank DSI-1", calls)
	}
}

func TestWlrRandrIntentsWrittenOnConstruction(t *testing.T) {
	var logs bytes.Buffer
	runtimeDir := t.TempDir()
	NewWlrRandr("HDMI-A-1", 270, runtimeDir, slog.New(slog.NewTextHandler(&logs, nil)))
	if logs.Len() > 0 {
		t.Errorf("unexpected log: %s", logs.String())
	}
	for name, want := range map[string]string{"rotation": "270", "output": "HDMI-A-1"} {
		got, err := os.ReadFile(filepath.Join(runtimeDir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s intent = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestWlrRandrWarnsWhenIntentsCannotBeWritten(t *testing.T) {
	var logs bytes.Buffer
	NewWlrRandr("HDMI-A-1", 0, filepath.Join(t.TempDir(), "missing"), slog.New(slog.NewTextHandler(&logs, nil)))
	if !strings.Contains(logs.String(), "intent file write failed") {
		t.Errorf("log = %q, want an intent write warning", logs.String())
	}
}

func TestWlrRandrSupported(t *testing.T) {
	r, _ := newTestRotator(t, 0)
	t.Setenv("PATH", t.TempDir())
	if r.Supported() {
		t.Error("Supported() = true with empty PATH")
	}
	installShim(t, queryNormal)
	if !r.Supported() {
		t.Error("Supported() = false with shim on PATH (must re-check per call)")
	}
}

func TestParseHeads(t *testing.T) {
	got := parseHeads([]byte(queryNormal + `DSI-1 "Unknown"
  Enabled: yes
  Transform: normal
HDMI-A-2 "Off"
  Enabled: no
  Transform: 270
`))
	want := []head{
		{name: "HDMI-A-1", enabled: true, transform: "normal"},
		{name: "DSI-1", enabled: true, transform: "normal"},
		{name: "HDMI-A-2", transform: "270"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("parseHeads = %+v, want %+v", got, want)
	}
	if got := parseHeads([]byte("  Enabled: yes\n\n")); len(got) != 0 {
		t.Errorf("fields before any output = %+v, want none", got)
	}
}

func TestPlanLayout(t *testing.T) {
	heads := []head{
		{name: "HDMI-A-1", enabled: true, transform: "normal"},
		{name: "DSI-1", enabled: true, transform: "normal"},
		{name: "DPI-1", transform: "normal"},
	}
	cases := []struct {
		name, target, transform string
		isolate                 bool
		heads                   []head
		want                    []string
		wantErr                 bool
	}{
		{"nothing to do", "HDMI-A-1", "normal", false, heads, nil, false},
		{"rotate only", "HDMI-A-1", "90", false, heads, []string{"--output", "HDMI-A-1", "--transform", "90"}, false},
		{"isolate skips disabled", "HDMI-A-1", "normal", true, heads, []string{"--output", "DSI-1", "--off"}, false},
		{"rotate and isolate in one call", "DSI-1", "180", true, heads,
			[]string{"--output", "DSI-1", "--transform", "180", "--output", "HDMI-A-1", "--off"}, false},
		{"re-enable disabled target", "DPI-1", "normal", true, heads,
			[]string{"--output", "DPI-1", "--on", "--transform", "normal", "--output", "HDMI-A-1", "--off", "--output", "DSI-1", "--off"}, false},
		{"missing target", "HDMI-A-2", "normal", true, heads, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := planLayout(tc.heads, tc.target, tc.transform, tc.isolate)
			if tc.wantErr != (err != nil) {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("args = %q, want %q", got, tc.want)
			}
		})
	}
}
