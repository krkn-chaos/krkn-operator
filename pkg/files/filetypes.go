package files

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"
)

// FileTypeLabelPrefix is the label prefix that records a file's user-defined
// type ("alerts", "metrics", …). It matches the key earlier operator versions
// used, so files typed before the feature was removed keep their type.
const FileTypeLabelPrefix = "file-type.krkn.krkn-chaos.dev/"

// ValidateFileType checks that a file type can be stored as a Kubernetes label
// value. An empty type is valid and means "untyped".
func ValidateFileType(fileType string) error {
	if fileType == "" {
		return nil
	}
	if problems := validation.IsValidLabelValue(fileType); len(problems) > 0 {
		return fmt.Errorf("invalid file type %q: %s", fileType, strings.Join(problems, "; "))
	}
	return nil
}

// ExtractFileTypeFromLabels returns the file type recorded on a file ConfigMap,
// or an empty string when the file is untyped.
//
// Well-formed ConfigMaps carry at most one file-type label because
// ApplyFileType removes the others whenever it stores one. If several are
// present anyway (hand-edited or legacy objects), the lexicographically first
// type is returned so repeated reads are stable; the next write through
// ApplyFileType keeps only that one and drops the rest.
func ExtractFileTypeFromLabels(labels map[string]string) string {
	fileType := ""
	for key, value := range labels {
		if value != "true" || !strings.HasPrefix(key, FileTypeLabelPrefix) {
			continue
		}
		candidate := strings.TrimPrefix(key, FileTypeLabelPrefix)
		if candidate == "" {
			continue
		}
		if fileType == "" || candidate < fileType {
			fileType = candidate
		}
	}
	return fileType
}

// ApplyFileType replaces any file type label with the supplied type. An empty
// type removes the association. All file-type label writes go through this
// function — including inside BuildFileLabelsWithType — so the label format and
// cleanup rules live in one place.
func ApplyFileType(labels map[string]string, fileType string) {
	for key := range labels {
		if strings.HasPrefix(key, FileTypeLabelPrefix) {
			delete(labels, key)
		}
	}
	if fileType == "" {
		return
	}
	labels[FileTypeLabelPrefix+fileType] = "true"
}
