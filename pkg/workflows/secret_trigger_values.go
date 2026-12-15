/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package workflows

import (
	"strings"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// secretTriggerEnvVars are trigger input variables whose values are bearer
// tokens (HTTP and Prometheus authentication). Workflows shared publicly
// (availableToAll) must never carry values for them: every reader of a public
// workflow receives the stored graph and studio layout, so the tokens would be
// recoverable. Keep in sync with the console's SECRET_TRIGGER_FIELDS.
var secretTriggerEnvVars = map[string]struct{}{
	"TRIGGER_HTTP_BEARER_TOKEN": {},
	"TRIGGER_PROM_TOKEN":        {},
}

// maxStudioLayoutScanDepth bounds the recursive studio layout scan. The layout
// is frontend-owned JSON; the bound keeps malformed or adversarial payloads
// from consuming unbounded stack.
const maxStudioLayoutScanDepth = 8

// FindSecretTriggerValue reports the first secret trigger variable that
// carries a non-empty value anywhere in the workflow graph or studio layout.
// The studio layout duplicates the per-node form values, so it is scanned too
// — the graph alone must not be trusted to carry every stored value.
//
// The second return value is false when no secret trigger value is present.
func FindSecretTriggerValue(graph map[string]krknv1alpha1.GraphScenarioNode, studioLayout map[string]interface{}) (string, bool) {
	for _, node := range graph {
		for envName := range secretTriggerEnvVars {
			if value, ok := node.Env[envName]; ok && strings.TrimSpace(value) != "" {
				return envName, true
			}
		}
	}
	return findSecretTriggerValueInLayout(studioLayout, 0)
}

// findSecretTriggerValueInLayout recursively walks the opaque studio layout
// looking for an object key matching a secret trigger variable with a
// non-empty string value.
func findSecretTriggerValueInLayout(value interface{}, depth int) (string, bool) {
	if depth > maxStudioLayoutScanDepth {
		return "", false
	}
	switch typed := value.(type) {
	case map[string]interface{}:
		for key, child := range typed {
			if _, secret := secretTriggerEnvVars[key]; secret {
				if str, ok := child.(string); ok && strings.TrimSpace(str) != "" {
					return key, true
				}
			}
			if envName, found := findSecretTriggerValueInLayout(child, depth+1); found {
				return envName, true
			}
		}
	case []interface{}:
		for _, item := range typed {
			if envName, found := findSecretTriggerValueInLayout(item, depth+1); found {
				return envName, true
			}
		}
	}
	return "", false
}
