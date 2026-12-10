package adapter

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MateEke/picture-frame/internal/display"
)

// WlrRandr implements display.Rotator by shelling wlr-randr. It also keeps an attached
// output the only one enabled. One mutex spans each whole query-then-apply.
type WlrRandr struct {
	mu         sync.Mutex
	log        *slog.Logger
	output     string // connector name, e.g. "HDMI-A-1"
	runtimeDir string // XDG_RUNTIME_DIR; "" skips intent-file writes (dev)
	drm        fs.FS  // /sys/class/drm
	desired    int    // counter-clockwise degrees
	applied    bool   // last sync for desired succeeded
}

// NewWlrRandr writes the intent files immediately: cog's launch script must see
// them even before labwc is up.
func NewWlrRandr(output string, desired int, runtimeDir string, log *slog.Logger) *WlrRandr {
	w := &WlrRandr{log: log, output: output, runtimeDir: runtimeDir, drm: os.DirFS("/sys/class/drm"), desired: desired}
	w.writeIntents()
	return w
}

// A wedged compositor must fail the exec, not hang the save/SSE/startup paths
// that hold w.mu.
const execTimeout = 5 * time.Second

// transformArg maps degrees to wlr-randr vocabulary ("0" is not accepted).
func transformArg(degrees int) (string, error) {
	switch degrees {
	case 0:
		return "normal", nil
	case 90, 180, 270:
		return strconv.Itoa(degrees), nil
	default:
		return "", fmt.Errorf("rotation must be 0, 90, 180 or 270, got %d", degrees)
	}
}

func (w *WlrRandr) Supported() bool {
	_, err := exec.LookPath("wlr-randr")
	return err == nil
}

func (w *WlrRandr) Set(ctx context.Context, degrees int) error {
	if _, err := transformArg(degrees); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if degrees == w.desired && w.applied {
		return nil // saves re-exec on unrelated config saves
	}
	w.desired = degrees
	w.writeIntents()
	return w.syncLocked(ctx)
}

func (w *WlrRandr) Reconcile(ctx context.Context) {
	// No wlr-randr (pre-rotation install): skip silently, this runs on every SSE connect.
	if !w.Supported() {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.syncLocked(ctx); err != nil {
		w.log.Warn("wlr-randr: reconcile failed", "err", err)
	}
}

// syncLocked applies only what differs from the compositor's current layout.
func (w *WlrRandr) syncLocked(ctx context.Context) error {
	want, err := transformArg(w.desired)
	if err != nil {
		return err
	}
	heads, err := w.queryLocked(ctx)
	if err != nil {
		w.applied = false
		return err
	}
	args, err := planLayout(heads, w.output, want, display.IsAttached(w.output, display.ReadConnectors(w.drm)))
	if err != nil {
		w.applied = false
		return err
	}
	if len(args) == 0 {
		w.applied = true
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, execTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "wlr-randr", args...).CombinedOutput() //nolint:gosec
	if err != nil {
		w.applied = false
		return fmt.Errorf("wlr-randr %s: %w (output: %s)", strings.Join(args, " "), err, out)
	}
	w.applied = true
	w.log.Info("wlr-randr: layout applied", "args", strings.Join(args, " "))
	return nil
}

// head is one output block of a wlr-randr listing.
type head struct {
	name      string
	enabled   bool
	transform string
}

// planLayout returns the args that rotate target and, if isolate, switch off every other
// output. Callers isolate only an attached target, so a wrong setting never blanks every screen.
func planLayout(heads []head, target, transform string, isolate bool) ([]string, error) {
	i := slices.IndexFunc(heads, func(h head) bool { return h.name == target })
	if i < 0 {
		return nil, fmt.Errorf("output %q not in wlr-randr listing", target)
	}
	var args []string
	if t := heads[i]; !t.enabled {
		args = append(args, "--output", target, "--on", "--transform", transform)
	} else if t.transform != transform {
		args = append(args, "--output", target, "--transform", transform)
	}
	if isolate {
		for _, h := range heads {
			if h.name != target && h.enabled {
				args = append(args, "--output", h.name, "--off")
			}
		}
	}
	return args, nil
}

func (w *WlrRandr) queryLocked(ctx context.Context) ([]head, error) {
	ctx, cancel := context.WithTimeout(ctx, execTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "wlr-randr").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("wlr-randr query: %w (output: %s)", err, out)
	}
	return parseHeads(out), nil
}

// parseHeads reads each unindented output line and its indented Enabled/Transform fields.
func parseHeads(out []byte) []head {
	var heads []head
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			name, _, _ := strings.Cut(strings.TrimSpace(line), " ")
			heads = append(heads, head{name: name})
			continue
		}
		if len(heads) == 0 {
			continue
		}
		h := &heads[len(heads)-1]
		field := strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(field, "Enabled:"); ok {
			h.enabled = strings.TrimSpace(v) == "yes"
		} else if v, ok := strings.CutPrefix(field, "Transform:"); ok {
			h.transform = strings.TrimSpace(v)
		}
	}
	return heads
}

// writeIntents records rotation and output for kiosk-browser-launch.sh (intent, not state).
func (w *WlrRandr) writeIntents() {
	if w.runtimeDir == "" {
		return
	}
	for name, value := range map[string]string{"rotation": strconv.Itoa(w.desired), "output": w.output} {
		path := filepath.Join(w.runtimeDir, name)
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			w.log.Warn("wlr-randr: intent file write failed", "path", path, "err", err)
		}
	}
}
