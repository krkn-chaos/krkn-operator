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

import "time"

// CreateMCPClientRequest is the body of POST /api/v1/mcp-clients.
type CreateMCPClientRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Groups      []string `json:"groups,omitempty"`
}

// UpdateMCPClientRequest is the body of PATCH /api/v1/mcp-clients/{name}.
// Only provided fields are updated; Groups replaces all group labels.
type UpdateMCPClientRequest struct {
	Description *string   `json:"description,omitempty"`
	Disabled    *bool     `json:"disabled,omitempty"`
	Groups      *[]string `json:"groups,omitempty"`
}

// MCPClientResponse is the admin view of a mcpClient account. It never contains
// token values or hashes, only token metadata.
type MCPClientResponse struct {
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	Disabled       bool       `json:"disabled"`
	Groups         []string   `json:"groups"`
	TokenID        string     `json:"tokenId"`
	TokenIssuedAt  *time.Time `json:"tokenIssuedAt,omitempty"`
	TokenExpiresAt *time.Time `json:"tokenExpiresAt,omitempty"`
	LastUsedAt     *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// MCPClientListResponse is the body of GET /api/v1/mcp-clients. MCPEnabled reports
// whether the operator's MCP endpoint is currently mounted, so the console
// can tell admins whether issued mcpClient tokens are usable.
type MCPClientListResponse struct {
	MCPClients []MCPClientResponse `json:"mcpClients"`
	Total      int                 `json:"total"`
	MCPEnabled bool                `json:"mcpEnabled"`
}

// IssueMCPClientTokenResponse is the one-time response of POST /api/v1/mcp-clients/{name}/token.
type IssueMCPClientTokenResponse struct {
	Token     string    `json:"token"`
	TokenID   string    `json:"tokenId"`
	ExpiresAt time.Time `json:"expiresAt"`
	Message   string    `json:"message"`
}
