package weather

import "testing"

func TestFromWMOKnownCodes(t *testing.T) {
	tests := []struct {
		code  int
		isDay bool
		want  string
	}{
		{0, true, "01d"},
		{0, false, "01n"},
		{1, true, "02d"},
		{2, true, "03d"},
		{3, false, "04n"},
		{45, true, "50d"},
		{51, true, "09d"},
		{63, true, "10d"},
		{75, true, "13d"},
		{81, false, "10n"},
		{86, true, "13d"},
		{95, true, "11d"},
		{99, false, "11n"},
	}
	for _, tc := range tests {
		if got := FromWMO(tc.code, tc.isDay); got != tc.want {
			t.Errorf("FromWMO(%d, %v) = %q, want %q", tc.code, tc.isDay, got, tc.want)
		}
	}
}

func TestFromWMOUnknownCodeIsCloudNotClear(t *testing.T) {
	// Codes above the currently documented range, plus a gap (4) and a
	// deliberately out-of-range value, must never render as sunshine.
	for _, code := range []int{4, 30, 100, 9999} {
		if got := FromWMO(code, true); got != "03d" {
			t.Errorf("FromWMO(%d, true) = %q, want 03d", code, got)
		}
		if got := FromWMO(code, false); got != "03n" {
			t.Errorf("FromWMO(%d, false) = %q, want 03n", code, got)
		}
	}
}
