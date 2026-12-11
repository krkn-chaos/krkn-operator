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

package auth

import (
	"fmt"
	"regexp"
)

// RoleMCPClient represents a mcpClient (machine) account. MCPClient accounts authenticate
// with opaque bearer tokens against the MCP endpoint only; they are never
// accepted on REST or WebSocket endpoints.
const RoleMCPClient Role = "mcpClient"

// MCPClientPrincipalPrefix is the prefix of mcpClient principal IDs ("mcpclient:<name>").
// Emails cannot contain ":", so this form never collides with a human user.
const MCPClientPrincipalPrefix = "mcpclient:"

// mcpClientNameRegex validates mcpClient names: 1-48 lowercase alphanumeric
// characters, starting and ending with an alphanumeric, dashes allowed inside.
var mcpClientNameRegex = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,46}[a-z0-9])?$`)

// IsValidMCPClientName reports whether name is a valid mcpClient account name.
func IsValidMCPClientName(name string) bool {
	return mcpClientNameRegex.MatchString(name)
}

// MCPClientPrincipalID returns the principal ID ("mcpclient:<name>") for a mcpClient
// account name, or an error when the name is invalid.
func MCPClientPrincipalID(name string) (string, error) {
	if !IsValidMCPClientName(name) {
		return "", fmt.Errorf("invalid mcpClient name %q", name)
	}
	return MCPClientPrincipalPrefix + name, nil
}

// ParseMCPClientPrincipalID extracts the mcpClient name from a principal ID. ok is
// true only when the id carries the mcpClient prefix AND the name is valid.
func ParseMCPClientPrincipalID(id string) (name string, ok bool) {
	if len(id) <= len(MCPClientPrincipalPrefix) {
		return "", false
	}
	if id[:len(MCPClientPrincipalPrefix)] != MCPClientPrincipalPrefix {
		return "", false
	}
	name = id[len(MCPClientPrincipalPrefix):]
	if !IsValidMCPClientName(name) {
		return "", false
	}
	return name, true
}
