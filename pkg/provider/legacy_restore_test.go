/*
Copyright 2026.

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

package provider

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/krkn-chaos/krknctl/pkg/backup"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestRestoreLegacyProviderConfigs_AppliesCompatibleSettingsToDestinationConfig(t *testing.T) {
	const (
		destinationNamespace = "destination-provider"
		destinationConfigMap = "destination-config"
	)

	schemaJSON := `[
        {"name":"setting","variable":"SETTING","type":"string","required":"false"},
        {"name":"port","variable":"PORT","type":"number","required":"false"}
    ]`
	existingConfigMap := legacyConfigMap(destinationNamespace, destinationConfigMap, map[string]string{
		"KEEP": "existing",
	})
	existingConfigMap.SetLabels(map[string]string{"keep-me": "true", ProviderConfigLabel: ProviderConfigLabelValue})
	client := newLegacyRestoreDynamicClient(legacyProvider("krkn-operator", true), existingConfigMap)
	client.PrependReactor("get", legacyProviderConfigRequestResource.Resource, func(action ktesting.Action) (bool, runtime.Object, error) {
		getAction := action.(ktesting.GetAction)
		return true, legacyProviderConfigRequest(getAction.GetNamespace(), getAction.GetName(), "krkn-operator", destinationNamespace, destinationConfigMap, schemaJSON), nil
	})

	err := RestoreLegacyProviderConfigs(context.Background(), client, "restore-ns", []backup.LegacyProviderConfig{{
		Provider: "krkn-operator",
		Values: map[string]string{
			"SETTING": "restored",
			"PORT":    "not-a-number",
		},
	}})
	if err != nil {
		t.Fatalf("RestoreLegacyProviderConfigs() error = %v", err)
	}

	configMap, err := client.Resource(legacyConfigMapResource).Namespace(destinationNamespace).Get(
		context.Background(), destinationConfigMap, metav1.GetOptions{},
	)
	if err != nil {
		t.Fatalf("get destination ConfigMap: %v", err)
	}
	data, _, err := unstructured.NestedStringMap(configMap.Object, "data")
	if err != nil {
		t.Fatalf("read destination ConfigMap data: %v", err)
	}
	if data["SETTING"] != "restored" {
		t.Fatalf("SETTING = %q, want %q", data["SETTING"], "restored")
	}
	if data["KEEP"] != "existing" {
		t.Fatalf("KEEP = %q, want %q", data["KEEP"], "existing")
	}
	if _, found := data["PORT"]; found {
		t.Fatal("incompatible PORT setting was applied")
	}
	labels := configMap.GetLabels()
	if labels["keep-me"] != "true" {
		t.Fatal("existing ConfigMap label was not preserved")
	}
	if labels[ProviderConfigLabel] != ProviderConfigLabelValue {
		t.Fatal("provider configuration label was not added")
	}
}

func TestRestoreLegacyProviderConfigs_SkipsMissingProvider(t *testing.T) {
	for _, test := range []struct {
		name        string
		destination string
		source      string
	}{
		{name: "ACM backup to normal destination", destination: "krkn-operator", source: "krkn-operator-acm"},
		{name: "normal backup to ACM destination", destination: "krkn-operator-acm", source: "krkn-operator"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := newLegacyRestoreDynamicClient(legacyProvider(test.destination, true))
			err := RestoreLegacyProviderConfigs(context.Background(), client, "restore-ns", []backup.LegacyProviderConfig{{
				Provider: test.source,
				Values:   map[string]string{"SETTING": "value"},
			}})
			if err != nil {
				t.Fatalf("RestoreLegacyProviderConfigs() error = %v", err)
			}

			configMaps, err := client.Resource(legacyConfigMapResource).Namespace("restore-ns").List(
				context.Background(), metav1.ListOptions{},
			)
			if err != nil {
				t.Fatalf("list destination ConfigMaps: %v", err)
			}
			if len(configMaps.Items) != 0 {
				t.Fatalf("created %d ConfigMaps for a missing provider", len(configMaps.Items))
			}
		})
	}
}

func TestRestoreLegacyProviderConfigs_RejectsUnlabeledConfigMap(t *testing.T) {
	const (
		destinationNamespace = "destination-provider"
		destinationConfigMap = "unrelated-config"
	)
	schemaJSON := `[{"name":"setting","variable":"SETTING","type":"string","required":"false"}]`
	unlabeled := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]interface{}{
			"name":      destinationConfigMap,
			"namespace": destinationNamespace,
		},
		"data": map[string]interface{}{"OTHER": "data"},
	}}
	client := newLegacyRestoreDynamicClient(legacyProvider("krkn-operator", true), unlabeled)
	client.PrependReactor("get", legacyProviderConfigRequestResource.Resource, func(action ktesting.Action) (bool, runtime.Object, error) {
		getAction := action.(ktesting.GetAction)
		return true, legacyProviderConfigRequest(getAction.GetNamespace(), getAction.GetName(), "krkn-operator", destinationNamespace, destinationConfigMap, schemaJSON), nil
	})
	err := RestoreLegacyProviderConfigs(context.Background(), client, "restore-ns", []backup.LegacyProviderConfig{{
		Provider: "krkn-operator",
		Values:   map[string]string{"SETTING": "value"},
	}})
	if err == nil {
		t.Fatal("expected error when updating unlabeled ConfigMap")
	}
	if !strings.Contains(err.Error(), "not a provider configuration") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRestoreLegacyProviderConfigs_ReturnsErrorOnFullTimeout(t *testing.T) {
	previousTimeout := legacyProviderDiscoveryTimeoutOverride
	legacyProviderDiscoveryTimeoutOverride = time.Millisecond
	defer func() { legacyProviderDiscoveryTimeoutOverride = previousTimeout }()

	client := newLegacyRestoreDynamicClient(legacyProvider("krkn-operator", true))
	err := RestoreLegacyProviderConfigs(context.Background(), client, "restore-ns", []backup.LegacyProviderConfig{{
		Provider: "krkn-operator",
		Values:   map[string]string{"SETTING": "value"},
	}})
	if err == nil {
		t.Fatal("expected error when all providers time out, got nil")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRestoreLegacyProviderConfigs_AppliesPartialResultsOnTimeout(t *testing.T) {
	previousTimeout := legacyProviderDiscoveryTimeoutOverride
	legacyProviderDiscoveryTimeoutOverride = 50 * time.Millisecond
	defer func() { legacyProviderDiscoveryTimeoutOverride = previousTimeout }()

	const (
		destinationNamespace = "destination-provider"
		destinationConfigMap = "destination-config"
	)
	schemaJSON := `[{"name":"setting","variable":"SETTING","type":"string","required":"false"}]`

	client := newLegacyRestoreDynamicClient(
		legacyProvider("krkn-operator", true),
		legacyProvider("stale-provider", true),
	)
	client.PrependReactor("get", legacyProviderConfigRequestResource.Resource, func(action ktesting.Action) (bool, runtime.Object, error) {
		getAction := action.(ktesting.GetAction)
		return true, &unstructured.Unstructured{Object: map[string]interface{}{
			"apiVersion": "krkn.krkn-chaos.dev/v1alpha1",
			"kind":       "KrknOperatorTargetProviderConfig",
			"metadata": map[string]interface{}{
				"name":      getAction.GetName(),
				"namespace": getAction.GetNamespace(),
			},
			"status": map[string]interface{}{
				"status": "Pending",
				"configData": map[string]interface{}{
					"krkn-operator": map[string]interface{}{
						"config-map":    destinationConfigMap,
						"namespace":     destinationNamespace,
						"config-schema": schemaJSON,
					},
				},
			},
		}}, nil
	})

	err := RestoreLegacyProviderConfigs(context.Background(), client, "restore-ns", []backup.LegacyProviderConfig{
		{Provider: "krkn-operator", Values: map[string]string{"SETTING": "restored"}},
	})
	if err != nil {
		t.Fatalf("RestoreLegacyProviderConfigs() error = %v", err)
	}

	configMap, err := client.Resource(legacyConfigMapResource).Namespace(destinationNamespace).Get(
		context.Background(), destinationConfigMap, metav1.GetOptions{},
	)
	if err != nil {
		t.Fatalf("get destination ConfigMap: %v", err)
	}
	data, _, err := unstructured.NestedStringMap(configMap.Object, "data")
	if err != nil {
		t.Fatalf("read destination ConfigMap data: %v", err)
	}
	if data["SETTING"] != "restored" {
		t.Fatalf("SETTING = %q, want %q", data["SETTING"], "restored")
	}
}

func newLegacyRestoreDynamicClient(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	listKinds := map[schema.GroupVersionResource]string{
		legacyProviderRegistrationResource:  "KrknOperatorTargetProviderList",
		legacyProviderConfigRequestResource: "KrknOperatorTargetProviderConfigList",
		legacyConfigMapResource:             "ConfigMapList",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), listKinds, objects...)
}

func legacyProvider(name string, active bool) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "krkn.krkn-chaos.dev/v1alpha1",
		"kind":       "KrknOperatorTargetProvider",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": "provider-system",
		},
		"spec": map[string]interface{}{
			"operator-name": name,
			"active":        active,
		},
	}}
}

func legacyConfigMap(namespace, name string, data map[string]string) *unstructured.Unstructured {
	values := make(map[string]interface{}, len(data))
	for key, value := range data {
		values[key] = value
	}
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": namespace,
			"labels": map[string]interface{}{
				ProviderConfigLabel: ProviderConfigLabelValue,
			},
		},
		"data": values,
	}}
}

func legacyProviderConfigRequest(namespace, name, provider, configNamespace, configMap, schemaJSON string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "krkn.krkn-chaos.dev/v1alpha1",
		"kind":       "KrknOperatorTargetProviderConfig",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": namespace,
		},
		"status": map[string]interface{}{
			"status": "Completed",
			"configData": map[string]interface{}{
				provider: map[string]interface{}{
					"config-map":    configMap,
					"namespace":     configNamespace,
					"config-schema": schemaJSON,
				},
			},
		},
	}}
}
