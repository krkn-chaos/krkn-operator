package files

import (
	"reflect"
	"strings"
	"testing"
)

func TestValidateFileType(t *testing.T) {
	tests := []struct {
		name     string
		fileType string
		wantErr  bool
	}{
		{name: "empty means untyped", fileType: ""},
		{name: "simple name", fileType: "alerts"},
		{name: "dashes and dots", fileType: "kube-config.v2"},
		{name: "mixed case and underscores", fileType: "Alerts_Team"},
		{name: "too long", fileType: strings.Repeat("a", 64), wantErr: true},
		{name: "space", fileType: "my alerts", wantErr: true},
		{name: "leading dash", fileType: "-alerts", wantErr: true},
		{name: "slash", fileType: "alerts/prod", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFileType(tt.fileType)
			if tt.wantErr && err == nil {
				t.Fatalf("expected an error for %q", tt.fileType)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected %q to be valid, got %v", tt.fileType, err)
			}
		})
	}
}

func TestApplyFileType(t *testing.T) {
	t.Run("sets a type", func(t *testing.T) {
		labels := map[string]string{AppNameLabel: AppName}
		ApplyFileType(labels, "alerts")

		if got := ExtractFileTypeFromLabels(labels); got != "alerts" {
			t.Fatalf("expected %q, got %q", "alerts", got)
		}
		if labels[FileTypeLabelPrefix+"alerts"] != "true" {
			t.Fatalf("expected the type label, got %v", labels)
		}
	})

	t.Run("replaces an existing type", func(t *testing.T) {
		labels := map[string]string{
			FileTypeLabelPrefix + "alerts":  "true",
			FileTypeLabelPrefix + "metrics": "true",
		}
		ApplyFileType(labels, "metrics")

		if got := ExtractFileTypeFromLabels(labels); got != "metrics" {
			t.Fatalf("expected %q, got %q", "metrics", got)
		}
		if _, stale := labels[FileTypeLabelPrefix+"alerts"]; stale {
			t.Fatalf("expected the previous type label to be removed, got %v", labels)
		}
	})

	t.Run("empty clears the type and keeps other labels", func(t *testing.T) {
		labels := map[string]string{
			FileTypeLabelPrefix + "alerts": "true",
			AppNameLabel:                   AppName,
		}
		ApplyFileType(labels, "")

		if got := ExtractFileTypeFromLabels(labels); got != "" {
			t.Fatalf("expected the type to be cleared, got %q", got)
		}
		if labels[AppNameLabel] != AppName {
			t.Fatalf("expected unrelated labels to be preserved, got %v", labels)
		}
	})
}

func TestExtractFileTypeFromLabels(t *testing.T) {
	tests := []struct {
		name   string
		labels map[string]string
		want   string
	}{
		{name: "no labels", labels: nil, want: ""},
		{name: "no type", labels: map[string]string{AppNameLabel: AppName}, want: ""},
		{
			name:   "ignores non-true values",
			labels: map[string]string{FileTypeLabelPrefix + "alerts": "false"},
			want:   "",
		},
		{
			name:   "reads the type",
			labels: map[string]string{FileTypeLabelPrefix + "alerts": "true"},
			want:   "alerts",
		},
		{
			name:   "reads the historical label key",
			labels: map[string]string{"file-type.krkn.krkn-chaos.dev/kubeconfig": "true"},
			want:   "kubeconfig",
		},
		{
			name: "multiple type labels return the lexicographically first",
			labels: map[string]string{
				FileTypeLabelPrefix + "metrics": "true",
				FileTypeLabelPrefix + "alerts":  "true",
			},
			want: "alerts",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExtractFileTypeFromLabels(tt.labels); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestExtractFileTypeFromLabels_DeterministicAcrossMapOrder(t *testing.T) {
	labels := map[string]string{
		FileTypeLabelPrefix + "metrics": "true",
		FileTypeLabelPrefix + "alerts":  "true",
		AppNameLabel:                    AppName,
	}

	// Go randomizes map iteration order, so a single call can pass by luck.
	// Repeated reads must return the same type every time.
	for i := 0; i < 100; i++ {
		if got := ExtractFileTypeFromLabels(labels); got != "alerts" {
			t.Fatalf("expected the lexicographically first type %q on call %d, got %q", "alerts", i, got)
		}
	}
}

func TestBuildFileLabelsWithType_StoresFileTypeThroughApplyFileType(t *testing.T) {
	t.Run("typed file carries exactly the ApplyFileType label", func(t *testing.T) {
		built := BuildFileLabelsWithType("file-1", "alerts", nil, false, FilePurposeFile, "alerts.yaml")

		// The label ApplyFileType writes must be present, with no extras, so
		// the format cannot drift between the two code paths.
		expected := map[string]string{}
		ApplyFileType(expected, "alerts")
		for key, value := range expected {
			if built[key] != value {
				t.Fatalf("expected BuildFileLabels to write %q=%q via ApplyFileType, got %q", key, value, built[key])
			}
		}
		for key := range built {
			if strings.HasPrefix(key, FileTypeLabelPrefix) && expected[key] == "" {
				t.Fatalf("expected no extra file-type labels, found %q", key)
			}
		}
		if got := ExtractFileTypeFromLabels(built); got != "alerts" {
			t.Fatalf("expected file type %q, got %q", "alerts", got)
		}
	})

	t.Run("untyped file carries no file-type label", func(t *testing.T) {
		built := BuildFileLabelsWithType("file-1", "", nil, false, FilePurposeFile, "alerts.yaml")
		if got := ExtractFileTypeFromLabels(built); got != "" {
			t.Fatalf("expected no file type, got %q", got)
		}
		for key := range built {
			if strings.HasPrefix(key, FileTypeLabelPrefix) {
				t.Fatalf("expected no file-type labels, found %q", key)
			}
		}
	})
}

func TestBuildFileLabels_DeprecatedWrapperKeepsHistoricalSignature(t *testing.T) {
	// pkg/files is a public API path shared across the ecosystem, so the
	// pre-file-type signature must keep compiling for external callers. The
	// wrapper must behave exactly like BuildFileLabelsWithType with an empty
	// type: an untyped file, never a silently rewritten one.
	legacy := BuildFileLabels("file-1", nil, false, FilePurposeFile, "alerts.yaml")
	untyped := BuildFileLabelsWithType("file-1", "", nil, false, FilePurposeFile, "alerts.yaml")

	if !reflect.DeepEqual(legacy, untyped) {
		t.Fatalf("expected the deprecated wrapper to match an untyped build,\nlegacy:  %v\nuntyped: %v", legacy, untyped)
	}
	if got := ExtractFileTypeFromLabels(legacy); got != "" {
		t.Fatalf("expected no file type from the deprecated wrapper, got %q", got)
	}
}
