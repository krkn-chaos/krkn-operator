package v1alpha1

import "testing"

func TestParseScenarioDuration(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		want      *int64
		wantError bool
	}{
		{name: "empty preserves unbounded", raw: "", want: nil},
		{name: "seconds", raw: "30s", want: int64Ptr(30)},
		{name: "minutes", raw: "5m", want: int64Ptr(300)},
		{name: "hours and minutes", raw: "1h30m", want: int64Ptr(5400)},
		{name: "zero duration rejected", raw: "0s", wantError: true},
		{name: "negative duration rejected", raw: "-5m", wantError: true},
		{name: "sub-second duration rejected", raw: "500ms", wantError: true},
		{name: "fractional seconds rejected", raw: "1.5s", wantError: true},
		{name: "fractional milliseconds rejected", raw: "1500ms", wantError: true},
		{name: "whitespace rejected", raw: " 30s ", wantError: true},
		{name: "invalid syntax rejected", raw: "not-a-duration", wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseScenarioDuration(tt.raw)
			if (err != nil) != tt.wantError {
				t.Fatalf("ParseScenarioDuration(%q) error = %v, want error: %v", tt.raw, err, tt.wantError)
			}
			if err != nil {
				return
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("ParseScenarioDuration(%q) = %d, want nil", tt.raw, *got)
				}
				return
			}
			if got == nil || *got != *tt.want {
				t.Fatalf("ParseScenarioDuration(%q) = %v, want %d", tt.raw, got, *tt.want)
			}
		})
	}
}

func int64Ptr(v int64) *int64 {
	return &v
}
