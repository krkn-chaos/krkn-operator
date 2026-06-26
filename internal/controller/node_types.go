package controller

import (
	"fmt"

	krknctlconfig "github.com/krkn-chaos/krknctl/pkg/config"
)

// TriggerNodeTag is the repository tag of the wait-only utility image used by
// trigger nodes in graph runs and scenario runs.
//
// Publish contract: the krkn-hub docker-compose "trigger" service declares
// quay.io/krkn-chaos/krkn-hub:trigger, and the hub's build-multiarch job
// republishes every compose tag — trigger included — into
// quay.io/krkn-chaos/krkn-hub-multiarch, the same repository all scenario
// images live in. Keeping the tag in the configured scenario repository means
// one repository policy (mirroring, signing, access) covers everything the
// operator runs. TestPublishedTriggerImageContract (internal/api, opt-in via
// KRKN_TRIGGER_IMAGE_CONTRACT=1) verifies the published image still carries
// the trigger metadata this operator depends on.
const TriggerNodeTag = "trigger"

// TriggerNodeImage returns the trigger utility image reference inside the
// public scenario repository the operator is configured with (by default
// quay.io/krkn-chaos/krkn-hub-multiarch), e.g.
// quay.io/krkn-chaos/krkn-hub-multiarch:trigger. Deriving the reference from
// the scenario repository base keeps trigger nodes aligned with the same
// repository the operator resolves scenario metadata and images from instead
// of pinning a second repository in code.
func TriggerNodeImage(config *krknctlconfig.Config) (string, error) {
	if config == nil {
		return "", fmt.Errorf("krknctl configuration is required to resolve the trigger image")
	}
	base, err := config.GetQuayImageURI()
	if err != nil {
		return "", fmt.Errorf("failed to build trigger image URI: %w", err)
	}
	return base + ":" + TriggerNodeTag, nil
}
