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

// Request validation shared by the typed agent facade handlers. Every check
// here runs BEFORE any backend call, so a rejected request creates nothing and
// renders the 400 invalid_argument envelope (never a 500 or a misleading 409).
package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// agentValidateGraphNodes requires every non-metadata node (IDs starting with
// "_" are metadata and skipped, matching the operator) to carry a complete,
// valid scenario reference: a non-empty name, an explicit private flag and a
// consistent registryName. The legacy node.name field is NOT accepted as a
// substitute; the operator would otherwise promote it to the scenario name and
// create a graph run whose scenario identity the caller never stated.
// Nodes are checked in sorted order so the reported node is deterministic.
// An empty graph is valid here (callers enforce their own emptiness rules).
func agentValidateGraphNodes(graph map[string]AgentGraphScenarioNodeInput) error {
	ids := make([]string, 0, len(graph))
	for id := range graph {
		if strings.HasPrefix(id, "_") {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ref := graph[id].Scenario
		if ref.Name == "" {
			return fmt.Errorf("node '%s': scenario is required (scenario.name must not be empty)", id)
		}
		if err := (krknv1alpha1.ScenarioReference{
			Name:         ref.Name,
			Private:      ref.Private,
			RegistryName: ref.RegistryName,
		}).Validate(); err != nil {
			return fmt.Errorf("node '%s': %w", id, err)
		}
	}
	return nil
}

// agentValidateScenarioName rejects scenario names that are not valid
// container tags (the operator's scenario-name pattern), so names carrying
// path or shell metacharacters never reach the registry provider.
func agentValidateScenarioName(name string) error {
	private := false
	if err := (krknv1alpha1.ScenarioReference{Name: name, Private: &private}).Validate(); err != nil {
		return fmt.Errorf("scenarioName must be a valid scenario name")
	}
	return nil
}

// agentValidateTargetRequestID rejects target request IDs that cannot name a
// KrknTargetRequest (they are generated UUIDs, so any valid Kubernetes object
// name is acceptable); an empty value is left to the backend's own required
// check. A well-formed but unknown ID is a not_found from the backend.
func agentValidateTargetRequestID(id string) error {
	if id == "" {
		return nil
	}
	if errs := validation.IsDNS1123Subdomain(id); len(errs) > 0 {
		return fmt.Errorf("targetRequestId is malformed")
	}
	return nil
}

// agentRejectInvalid renders a 400 invalid_argument envelope for a non-nil
// validation error and reports whether the request was rejected. The error
// text must be caller-facing validation context only.
func agentRejectInvalid(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	agentWriteEnvelope(w, r, AgentInvalidArgumentError(err.Error()))
	return true
}
