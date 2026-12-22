package redact_test

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/MateEke/picture-frame/internal/redact"
)

func TestPathRedactsAndCaps(t *testing.T) {
	if got := redact.Path("open /home/u/secret.toml: denied"); strings.Contains(got, "/home") {
		t.Errorf("path leaked: %q", got)
	}
	if got := redact.Path("no paths here"); got != "no paths here" {
		t.Errorf("clean string changed: %q", got)
	}
	if got := redact.Path(strings.Repeat("x", 200)); len(got) > 164 {
		t.Errorf("length not capped: %d", len(got))
	}
	if in := strings.Repeat("x", 160); redact.Path(in) != in {
		t.Error("exact-maxLen string must pass unchanged")
	}
}

func TestURLDropsRequestURL(t *testing.T) {
	cause := errors.New("connection refused")
	reqErr := &url.Error{Op: "Get", URL: "https://host/data?key=s3cret", Err: cause}

	for _, err := range []error{reqErr, fmt.Errorf("list: %w", reqErr)} {
		if got := redact.URL(err); !errors.Is(got, cause) || strings.Contains(got.Error(), "s3cret") {
			t.Errorf("URL(%v) = %v, want the bare cause", err, got)
		}
	}
	if got := redact.URL(cause); !errors.Is(got, cause) {
		t.Errorf("unrelated error changed: %v", got)
	}
}
