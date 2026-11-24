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

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// Labels applied to KrknMCPClient resources and their token Secrets.
const (
	// MCPClientAccountLabel marks a KrknMCPClient resource.
	MCPClientAccountLabel = "krkn.krkn-chaos.dev/mcp-client-account"
	// MCPClientNameLabel identifies the mcpClient a token Secret belongs to.
	MCPClientNameLabel = "krkn.krkn-chaos.dev/mcp-client"
	// MCPClientTokenLabel marks a Secret holding a mcpClient token hash.
	MCPClientTokenLabel = "krkn.krkn-chaos.dev/mcp-client-token" // #nosec G101 -- Kubernetes label key, not a credential value
)

// KrknMCPClientSpec defines the desired state of KrknMCPClient.
// A KrknMCPClient is a machine identity used by AI agents to access the MCP
// endpoint. Group membership is expressed via group labels on the resource.
type KrknMCPClientSpec struct {
	// Description is a human-readable description of the MCP client's purpose
	// +kubebuilder:validation:MaxLength=256
	// +optional
	Description string `json:"description,omitempty"`

	// Disabled disables the MCP client: token verification fails immediately
	// +optional
	Disabled bool `json:"disabled,omitempty"`
}

// KrknMCPClientStatus defines the observed state of KrknMCPClient.
type KrknMCPClientStatus struct {
	// TokenID identifies the currently active token
	// +optional
	TokenID string `json:"tokenId,omitempty"`

	// TokenIssuedAt is the timestamp when the active token was issued
	// +optional
	TokenIssuedAt *metav1.Time `json:"tokenIssuedAt,omitempty"`

	// TokenExpiresAt is the timestamp when the active token expires
	// +optional
	TokenExpiresAt *metav1.Time `json:"tokenExpiresAt,omitempty"`

	// LastUsedAt is the timestamp of the MCP client's last authenticated request
	// +optional
	LastUsedAt *metav1.Time `json:"lastUsedAt,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Disabled",type=boolean,JSONPath=`.spec.disabled`
// +kubebuilder:printcolumn:name="TokenExpires",type="date",JSONPath=`.status.tokenExpiresAt`
// +kubebuilder:printcolumn:name="LastUsed",type="date",JSONPath=`.status.lastUsedAt`
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:shortName=krmcpclient
// +kubebuilder:metadata:labels=app.kubernetes.io/name=krkn-operator

// KrknMCPClient is the Schema for the krknmcpclients API.
// It represents a machine identity for the krkn-operator MCP endpoint.
//
// The KrknMCPClient CRD must be labeled with:
//   - krkn.krkn-chaos.dev/mcp-client-account: "true"
//   - group.krkn.krkn-chaos.dev/<group>: "true" for each group the mcpClient
//     belongs to (see groupauth.GroupLabelPrefix)
type KrknMCPClient struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   KrknMCPClientSpec   `json:"spec,omitempty"`
	Status KrknMCPClientStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// KrknMCPClientList contains a list of KrknMCPClient.
type KrknMCPClientList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []KrknMCPClient `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(GroupVersion, &KrknMCPClient{}, &KrknMCPClientList{})
		return nil
	})
}
