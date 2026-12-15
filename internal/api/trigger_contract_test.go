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

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/krkn-chaos/krknctl/pkg/provider"
	"github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/typing"
)

// These tests pin the publish contract of the trigger utility image
// (quay.io/krkn-chaos/krkn-hub-multiarch:trigger), observed on the published
// image in December 2026:
//
//   - krknctl.input_fields is an empty JSON array ("[]"): the trigger image
//     declares no scenario-specific inputs, and its krknctl.is_a_scenario
//     label is false (so krknctl versions that validate that label reject
//     trigger detail lookups with a "not a scenario" error).
//   - krknctl.input_fields.global carries the shared global environment
//     metadata, including the TRIGGER_* / TRIGGERS_* fields consumed by
//     trigger nodes (e.g. TRIGGER_COMMAND, TRIGGER_HTTP_URL,
//     TRIGGERS_MODE).
//
// Because of that layout, POST /scenarios/detail/trigger must resolve the
// trigger inputs through the shared global-environment metadata (the same
// path used by POST /scenarios/globals/trigger) instead of the scenario
// input_fields label. If the image labels ever change shape, these tests
// fail and the trigger resolution in handlers.go must be revisited.

// triggerContractString is a small helper to build *string literals inline.
func triggerContractString(s string) *string { return &s }

// triggerContractGlobalDetail mirrors krknctl.input_fields.global of the
// published trigger image (representative subset): trigger fields, a small
// number of shared scenario fields, and the "triggers" group that the
// console's trigger editor uses to organize the trigger inputs.
func triggerContractGlobalDetail() *models.ScenarioDetail {
	digest := "sha256:86ab78d4e3aed9588d2265f32487f7f73a70909c556b6b43949e291291936e13"
	title := "Krkn Base Image"
	description := "This is the krkn base image."
	return &models.ScenarioDetail{
		ScenarioTag: models.ScenarioTag{
			Name:   TriggerScenarioName,
			Digest: &digest,
		},
		Title:       title,
		Description: description,
		Fields: []typing.InputField{
			{Name: triggerContractString("triggers"), Type: typing.Group, Group: triggerContractString("triggers")},
			{Name: triggerContractString("mode"), Variable: triggerContractString("TRIGGERS_MODE"), Type: typing.String, Group: triggerContractString("triggers")},
			{Name: triggerContractString("timeout"), Variable: triggerContractString("TRIGGERS_TIMEOUT"), Type: typing.String, Group: triggerContractString("triggers")},
			{Name: triggerContractString("command"), Variable: triggerContractString("TRIGGER_COMMAND"), Type: typing.String, Group: triggerContractString("triggers")},
			{Name: triggerContractString("expected rc"), Variable: triggerContractString("TRIGGER_EXPECTED_RC"), Type: typing.String, Group: triggerContractString("triggers")},
			{Name: triggerContractString("url"), Variable: triggerContractString("TRIGGER_HTTP_URL"), Type: typing.String, Group: triggerContractString("triggers")},
			{Name: triggerContractString("bearer token"), Variable: triggerContractString("TRIGGER_HTTP_BEARER_TOKEN"), Type: typing.String, Secret: true, Group: triggerContractString("triggers")},
			{Name: triggerContractString("prom url"), Variable: triggerContractString("TRIGGER_PROM_URL"), Type: typing.String, Group: triggerContractString("triggers")},
			// Shared global environment fields unrelated to triggers must be
			// passed through unfiltered; the console filters client-side.
			{Name: triggerContractString("wait time"), Variable: triggerContractString("WAIT_TIME"), Type: typing.String, Default: triggerContractString("60")},
		},
	}
}

// triggerContractDetailError mirrors how current krknctl versions answer a
// scenario-detail lookup for the trigger tag: the image declares
// krknctl.is_a_scenario=false, so the lookup is rejected outright. Older
// krknctl versions returned a detail whose krknctl.input_fields parsed as an
// empty list — either way the scenario detail path cannot supply trigger
// inputs.
func triggerContractDetailError() error {
	return fmt.Errorf("image %q is not a scenario: image is not a scenario", TriggerScenarioName)
}

// triggerContractProvider returns a handler with a provider mock shaped like
// the published krkn-hub-multiarch repository and a configurable global
// environment resolver.
func triggerContractHandler(t *testing.T, globalFn func(string, *models.RegistryV2) (*models.ScenarioDetail, error)) (*Handler, *mockScenarioProvider) {
	t.Helper()
	mock := &mockScenarioProvider{
		err: map[string]error{
			TriggerScenarioName: triggerContractDetailError(),
		},
		tags: []models.ScenarioTag{
			{Name: TriggerScenarioName},
			{Name: "pod-scenarios"},
		},
		globalFn: globalFn,
	}
	handler := &Handler{scenarioProviderFactory: func(provider.Mode) (provider.ScenarioDataProvider, error) {
		return mock, nil
	}}
	return handler, mock
}

// findResponseField returns the response field with the given variable name.
func findResponseField(t *testing.T, response ScenarioDetailResponse, variable string) *InputFieldResponse {
	t.Helper()
	for i := range response.Fields {
		if response.Fields[i].Variable != nil && *response.Fields[i].Variable == variable {
			return &response.Fields[i]
		}
	}
	t.Fatalf("expected field %q in response, got fields %+v", variable, response.Fields)
	return nil
}

// TestPostScenarioDetailTriggerImageContract verifies that the detail endpoint
// resolves trigger inputs from the shared global metadata rather than the
// trigger image's empty input_fields label: the console's trigger editor calls
// POST /scenarios/detail/trigger and expects the TRIGGER_* fields.
func TestPostScenarioDetailTriggerImageContract(t *testing.T) {
	handler, mock := triggerContractHandler(t, func(scenario string, _ *models.RegistryV2) (*models.ScenarioDetail, error) {
		if scenario != TriggerScenarioName {
			t.Fatalf("unexpected global environment lookup for scenario %q", scenario)
		}
		return triggerContractGlobalDetail(), nil
	})

	req := httptest.NewRequest(http.MethodPost, ScenariosDetailPath+"/"+TriggerScenarioName, strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	handler.PostScenarioDetail(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var response ScenarioDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(response.Fields) == 0 {
		t.Fatal("expected trigger fields resolved from global environment metadata, got none")
	}
	command := findResponseField(t, response, "TRIGGER_COMMAND")
	if command.TriggerType == nil || *command.TriggerType != "command" {
		t.Errorf("expected TRIGGER_COMMAND trigger_type %q, got %+v", "command", command.TriggerType)
	}
	token := findResponseField(t, response, "TRIGGER_HTTP_BEARER_TOKEN")
	if token.TriggerType == nil || *token.TriggerType != "http" {
		t.Errorf("expected TRIGGER_HTTP_BEARER_TOKEN trigger_type %q, got %+v", "http", token.TriggerType)
	}
	if !token.Secret {
		t.Error("expected TRIGGER_HTTP_BEARER_TOKEN secret flag to be preserved")
	}
	promURL := findResponseField(t, response, "TRIGGER_PROM_URL")
	if promURL.TriggerType == nil || *promURL.TriggerType != "prometheus" {
		t.Errorf("expected TRIGGER_PROM_URL trigger_type %q, got %+v", "prometheus", promURL.TriggerType)
	}
	if mode := findResponseField(t, response, "TRIGGERS_MODE"); mode.TriggerType != nil {
		t.Errorf("expected TRIGGERS_MODE to have no trigger_type, got %q", *mode.TriggerType)
	}
	// Shared global fields are served alongside trigger fields; the console
	// filters client-side.
	findResponseField(t, response, "WAIT_TIME")

	if mock.detailCalls.Load() != 0 {
		t.Errorf("expected no GetScenarioDetail call for trigger, got %d", mock.detailCalls.Load())
	}
}

// TestPostScenarioDetailTriggerFallsBackToSharedMetadata verifies the
// fallback that resolves the trigger inputs from another catalog tag when the
// trigger tag itself does not carry the global metadata labels.
func TestPostScenarioDetailTriggerFallsBackToSharedMetadata(t *testing.T) {
	handler, _ := triggerContractHandler(t, func(scenario string, _ *models.RegistryV2) (*models.ScenarioDetail, error) {
		if scenario == TriggerScenarioName {
			return nil, provider.ErrLabelNotFound
		}
		return triggerContractGlobalDetail(), nil
	})

	req := httptest.NewRequest(http.MethodPost, ScenariosDetailPath+"/"+TriggerScenarioName, strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	handler.PostScenarioDetail(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var response ScenarioDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	findResponseField(t, response, "TRIGGER_COMMAND")
}

// TestPostScenarioGlobalsTriggerImageContract verifies the globals endpoint
// keeps serving the same trigger metadata for the published image.
func TestPostScenarioGlobalsTriggerImageContract(t *testing.T) {
	handler, _ := triggerContractHandler(t, func(scenario string, _ *models.RegistryV2) (*models.ScenarioDetail, error) {
		if scenario != TriggerScenarioName {
			t.Fatalf("unexpected global environment lookup for scenario %q", scenario)
		}
		return triggerContractGlobalDetail(), nil
	})

	req := httptest.NewRequest(http.MethodPost, ScenariosGlobalsPath+"/"+TriggerScenarioName, strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	handler.PostScenarioGlobals(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var response ScenarioDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	findResponseField(t, response, "TRIGGER_COMMAND")
	findResponseField(t, response, "TRIGGERS_MODE")
}

// TestPostScenarioDetailTriggerNotFound verifies the detail endpoint reports
// 404 when no tag in the registry publishes the shared global metadata.
func TestPostScenarioDetailTriggerNotFound(t *testing.T) {
	handler, _ := triggerContractHandler(t, func(string, *models.RegistryV2) (*models.ScenarioDetail, error) {
		return nil, provider.ErrLabelNotFound
	})

	req := httptest.NewRequest(http.MethodPost, ScenariosDetailPath+"/"+TriggerScenarioName, strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	handler.PostScenarioDetail(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestPublishedTriggerImageContract verifies the label contract of the
// actually published trigger image through the production krknctl provider.
// It hits quay.io and is skipped unless KRKN_TRIGGER_IMAGE_CONTRACT=1 so CI
// stays hermetic.
func TestPublishedTriggerImageContract(t *testing.T) {
	if os.Getenv("KRKN_TRIGGER_IMAGE_CONTRACT") == "" {
		t.Skip("set KRKN_TRIGGER_IMAGE_CONTRACT=1 to run the live trigger image contract test")
	}

	scenarioProvider, err := createScenarioProvider(provider.Quay)
	if err != nil {
		t.Fatalf("failed to create provider: %v", err)
	}

	// The trigger image declares no scenario inputs. krknctl versions that
	// validate the is_a_scenario label reject the detail lookup outright;
	// older versions return a detail with an empty input_fields list. Both
	// outcomes are acceptable — what matters is that the scenario detail
	// path can never supply trigger inputs.
	detail, err := scenarioProvider.GetScenarioDetail(TriggerScenarioName, nil)
	switch {
	case err != nil && strings.Contains(err.Error(), "is not a scenario"):
		// Newer krknctl: rejected because krknctl.is_a_scenario=false.
	case err != nil:
		t.Fatalf("GetScenarioDetail(trigger) failed: %v", err)
	case detail == nil:
		t.Fatal("GetScenarioDetail(trigger) returned no detail; the trigger tag must exist in the scenario repository")
	case len(detail.Fields) != 0:
		t.Errorf("expected empty krknctl.input_fields on the trigger image, got %d fields; the trigger detail resolution contract must be revisited", len(detail.Fields))
	}

	// The trigger inputs are published in the shared global metadata.
	globalDetail, err := scenarioProvider.GetGlobalEnvironment(nil, TriggerScenarioName)
	if err != nil {
		t.Fatalf("GetGlobalEnvironment(trigger) failed: %v", err)
	}
	if globalDetail == nil {
		t.Fatal("GetGlobalEnvironment(trigger) returned no detail; the trigger tag must publish krknctl.input_fields.global")
	}
	variables := make(map[string]bool)
	for _, field := range globalDetail.Fields {
		if field.Variable != nil {
			variables[*field.Variable] = true
		}
	}
	for _, expected := range []string{"TRIGGER_COMMAND", "TRIGGER_HTTP_URL", "TRIGGER_PROM_URL", "TRIGGERS_MODE", "TRIGGERS_TIMEOUT"} {
		if !variables[expected] {
			t.Errorf("expected %s in the trigger image global metadata, available variables: %v", expected, variables)
		}
	}
}
