package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestPostScenarioRunDurationRoundTrip(t *testing.T) {
	handler := setupScenarioRunTestHandler("test-request-id", map[string]string{
		"test-cluster": "YXBpVmVyc2lvbjogdjEKa2luZDogQ29uZmlnCmNsdXN0ZXJzOiBbXQpjb250ZXh0czogW10KdXNlcnM6IFtd",
	})

	request := `{"targetRequestId":"test-request-id","targetClusters":{"krkn-operator":["test-cluster"]},"scenario":{"name":"pod-delete","private":false},"duration":"1h30m"}`
	response := httptest.NewRecorder()
	handler.PostScenarioRun(response, httptest.NewRequest(http.MethodPost, ScenariosRunPath, strings.NewReader(request)))
	if response.Code != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201: %s", response.Code, response.Body.String())
	}

	var created ScenarioRunCreateResponse
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Duration != "1h30m" {
		t.Fatalf("create response duration = %q, want 1h30m", created.Duration)
	}

	var run krknv1alpha1.KrknScenarioRun
	if err := handler.client.Get(context.Background(), client.ObjectKey{Name: created.ScenarioRunName, Namespace: "default"}, &run); err != nil {
		t.Fatal(err)
	}
	if run.Spec.Duration != "1h30m" {
		t.Fatalf("persisted spec.duration = %q, want 1h30m", run.Spec.Duration)
	}

	statusRec := httptest.NewRecorder()
	handler.GetScenarioRunStatus(statusRec, httptest.NewRequest(http.MethodGet, ScenariosRunPath+"/"+created.ScenarioRunName, nil))
	if statusRec.Code != http.StatusCreated && statusRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", statusRec.Code, statusRec.Body.String())
	}
	var status ScenarioRunStatusResponse
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Duration != "1h30m" {
		t.Fatalf("status duration = %q, want 1h30m", status.Duration)
	}

	listRec := httptest.NewRecorder()
	handler.ListScenarioRuns(listRec, httptest.NewRequest(http.MethodGet, ScenariosRunPath, nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET list = %d: %s", listRec.Code, listRec.Body.String())
	}
	var list ScenarioRunListResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.ScenarioRuns) != 1 || list.ScenarioRuns[0].Duration != "1h30m" {
		t.Fatalf("list duration = %+v, want 1h30m", list.ScenarioRuns)
	}

	replay, err := handler.reconstructScenarioRunPayload(context.Background(), &run)
	if err != nil {
		t.Fatalf("reconstructScenarioRunPayload() error = %v", err)
	}
	if replay.Duration != "1h30m" {
		t.Fatalf("replay duration = %q, want 1h30m", replay.Duration)
	}
}

func TestPostScenarioRunDurationValidation(t *testing.T) {
	cases := []struct {
		name         string
		durationJSON string
		wantCode     int
		wantDuration string
	}{
		{name: "omitted", wantCode: http.StatusCreated, wantDuration: ""},
		{name: "valid 30s", durationJSON: `,"duration":"30s"`, wantCode: http.StatusCreated, wantDuration: "30s"},
		{name: "invalid syntax", durationJSON: `,"duration":"invalid"`, wantCode: http.StatusBadRequest},
		{name: "zero rejected", durationJSON: `,"duration":"0s"`, wantCode: http.StatusBadRequest},
		{name: "negative rejected", durationJSON: `,"duration":"-5m"`, wantCode: http.StatusBadRequest},
		{name: "sub-second rejected", durationJSON: `,"duration":"500ms"`, wantCode: http.StatusBadRequest},
		{name: "fractional seconds rejected", durationJSON: `,"duration":"1.5s"`, wantCode: http.StatusBadRequest},
		{name: "fractional milliseconds rejected", durationJSON: `,"duration":"1500ms"`, wantCode: http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := setupScenarioRunTestHandler("test-request-id", map[string]string{
				"test-cluster": "YXBpVmVyc2lvbjogdjEKa2luZDogQ29uZmlnCmNsdXN0ZXJzOiBbXQpjb250ZXh0czogW10KdXNlcnM6IFtd",
			})
			body := fmt.Sprintf(`{"targetRequestId":"test-request-id","targetClusters":{"krkn-operator":["test-cluster"]},"scenario":{"name":"pod-delete","private":false}%s}`, tc.durationJSON)
			rec := httptest.NewRecorder()
			handler.PostScenarioRun(rec, httptest.NewRequest(http.MethodPost, ScenariosRunPath, strings.NewReader(body)))
			if rec.Code != tc.wantCode {
				t.Fatalf("POST status = %d, want %d: %s", rec.Code, tc.wantCode, rec.Body.String())
			}
			var runs krknv1alpha1.KrknScenarioRunList
			if err := handler.client.List(context.Background(), &runs, client.InNamespace("default")); err != nil {
				t.Fatal(err)
			}
			if tc.wantCode != http.StatusCreated {
				if len(runs.Items) != 0 {
					t.Fatalf("expected 0 ScenarioRuns created on invalid duration, got %d", len(runs.Items))
				}
				return
			}
			if len(runs.Items) != 1 || runs.Items[0].Spec.Duration != tc.wantDuration {
				t.Fatalf("persisted runs = %+v, want duration %q", runs.Items, tc.wantDuration)
			}
		})
	}
}
