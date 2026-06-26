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
	"testing"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

func triggerWorkflowGraph(env map[string]string) map[string]krknv1alpha1.GraphScenarioNode {
	private := false
	return map[string]krknv1alpha1.GraphScenarioNode{
		"wait-for-trigger": {
			NodeType: krknv1alpha1.GraphNodeTypeTrigger,
			Scenario: krknv1alpha1.ScenarioReference{Name: krknv1alpha1.GraphNodeTypeTrigger, Private: &private},
			Env:      env,
		},
	}
}

func TestFindSecretTriggerValue(t *testing.T) {
	tests := []struct {
		name        string
		graph       map[string]krknv1alpha1.GraphScenarioNode
		studioLayout map[string]interface{}
		wantFound   bool
		wantEnvName string
	}{
		{
			name:        "no env values is clean",
			graph:       triggerWorkflowGraph(map[string]string{"TRIGGER_COMMAND": "oc get ns"}),
			wantFound:   false,
		},
		{
			name:        "empty secret values are clean",
			graph:       triggerWorkflowGraph(map[string]string{"TRIGGER_HTTP_BEARER_TOKEN": "  "}),
			wantFound:   false,
		},
		{
			name:        "http bearer token in graph is detected",
			graph:       triggerWorkflowGraph(map[string]string{"TRIGGER_HTTP_BEARER_TOKEN": "secret-token"}),
			wantFound:   true,
			wantEnvName: "TRIGGER_HTTP_BEARER_TOKEN",
		},
		{
			name:        "prometheus token in graph is detected",
			graph:       triggerWorkflowGraph(map[string]string{"TRIGGER_PROM_TOKEN": "secret-token"}),
			wantFound:   true,
			wantEnvName: "TRIGGER_PROM_TOKEN",
		},
		{
			name: "token in studio layout is detected",
			graph: triggerWorkflowGraph(map[string]string{
				"TRIGGER_COMMAND": "oc get ns",
			}),
			studioLayout: map[string]interface{}{
				"nodes": []interface{}{
					map[string]interface{}{
						"nodeId": "wait-for-trigger",
						"config": map[string]interface{}{
							"scenarioFormValues": map[string]interface{}{
								"TRIGGER_PROM_TOKEN": "secret-token",
							},
						},
					},
				},
			},
			wantFound:   true,
			wantEnvName: "TRIGGER_PROM_TOKEN",
		},
		{
			name: "empty token in studio layout is clean",
			graph: triggerWorkflowGraph(map[string]string{
				"TRIGGER_COMMAND": "oc get ns",
			}),
			studioLayout: map[string]interface{}{
				"nodes": []interface{}{
					map[string]interface{}{
						"config": map[string]interface{}{
							"scenarioFormValues": map[string]interface{}{
								"TRIGGER_PROM_TOKEN": "",
							},
						},
					},
				},
			},
			wantFound: false,
		},
		{
			name:        "non-string studio layout values are ignored",
			graph:       triggerWorkflowGraph(nil),
			studioLayout: map[string]interface{}{"TRIGGER_PROM_TOKEN": float64(42)},
			wantFound:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			envName, found := FindSecretTriggerValue(tt.graph, tt.studioLayout)
			if found != tt.wantFound {
				t.Fatalf("FindSecretTriggerValue() found = %v (env %q), want %v", found, envName, tt.wantFound)
			}
			if tt.wantFound && envName != tt.wantEnvName {
				t.Errorf("FindSecretTriggerValue() env = %q, want %q", envName, tt.wantEnvName)
			}
		})
	}
}
