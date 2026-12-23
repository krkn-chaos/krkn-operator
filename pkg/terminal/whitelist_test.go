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

package terminal

import (
	"errors"
	"testing"
)

func TestValidateCommand(t *testing.T) {
	tests := []struct {
		name        string
		cmd         *ParsedCommand
		wantErr     bool
		expectedErr error
	}{
		{
			name: "valid kubectl get",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "get",
				Args:         []string{"pods"},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     false,
			expectedErr: nil,
		},
		{
			name: "valid oc get",
			cmd: &ParsedCommand{
				Command:      "oc",
				Subcommand:   "get",
				Args:         []string{"routes"},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     false,
			expectedErr: nil,
		},
		{
			name: "valid kubectl describe",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "describe",
				Args:         []string{"pod", "nginx"},
				Flags:        map[string]string{"namespace": "default"},
				BooleanFlags: []string{},
			},
			wantErr:     false,
			expectedErr: nil,
		},
		{
			name: "valid kubectl logs",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "logs",
				Args:         []string{"nginx"},
				Flags:        map[string]string{"tail": "100"},
				BooleanFlags: []string{"timestamps"},
			},
			wantErr:     false,
			expectedErr: nil,
		},
		{
			name: "valid kubectl top",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "top",
				Args:         []string{"nodes"},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     false,
			expectedErr: nil,
		},
		{
			name: "valid kubectl explain",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "explain",
				Args:         []string{"pods"},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     false,
			expectedErr: nil,
		},
		{
			name: "valid kubectl version",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "version",
				Args:         []string{},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     false,
			expectedErr: nil,
		},
		{
			name: "invalid command - not kubectl or oc",
			cmd: &ParsedCommand{
				Command:      "bash",
				Subcommand:   "get",
				Args:         []string{},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotFound,
		},
		{
			name: "invalid subcommand - write operation",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "delete",
				Args:         []string{"pod", "nginx"},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "invalid subcommand - apply",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "apply",
				Args:         []string{},
				Flags:        map[string]string{"filename": "deploy.yaml"},
				BooleanFlags: []string{},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "invalid subcommand - create",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "create",
				Args:         []string{},
				Flags:        map[string]string{},
				BooleanFlags: []string{},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "blocked flag - watch",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "get",
				Args:         []string{"pods"},
				Flags:        map[string]string{},
				BooleanFlags: []string{"watch"},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "blocked flag - w (short)",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "get",
				Args:         []string{"pods"},
				Flags:        map[string]string{},
				BooleanFlags: []string{"w"},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "blocked flag - follow",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "logs",
				Args:         []string{"nginx"},
				Flags:        map[string]string{},
				BooleanFlags: []string{"follow"},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "blocked flag - f (short)",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "logs",
				Args:         []string{"nginx"},
				Flags:        map[string]string{},
				BooleanFlags: []string{"f"},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "blocked flag - watch with value",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "get",
				Args:         []string{"pods"},
				Flags:        map[string]string{"watch": "true"},
				BooleanFlags: []string{},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "blocked flag - watch-only",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "get",
				Args:         []string{"pods"},
				Flags:        map[string]string{},
				BooleanFlags: []string{"watch-only"},
			},
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name: "valid command with allowed flags",
			cmd: &ParsedCommand{
				Command:      "kubectl",
				Subcommand:   "get",
				Args:         []string{"pods"},
				Flags:        map[string]string{"namespace": "default", "output": "yaml"},
				BooleanFlags: []string{"show-labels", "all-namespaces"},
			},
			wantErr:     false,
			expectedErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateCommand(tt.cmd)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateCommand() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr && !errors.Is(err, tt.expectedErr) {
				t.Errorf("ValidateCommand() error = %v, want %v", err, tt.expectedErr)
			}
		})
	}
}

func TestIsStreamingFlag(t *testing.T) {
	tests := []struct {
		name     string
		flagName string
		want     bool
	}{
		{"watch flag", "watch", true},
		{"w flag", "w", true},
		{"follow flag", "follow", true},
		{"f flag", "f", true},
		{"watch-only flag", "watch-only", true},
		{"namespace flag", "namespace", false},
		{"output flag", "output", false},
		{"all-namespaces flag", "all-namespaces", false},
		{"show-labels flag", "show-labels", false},
		{"with dashes", "--watch", true},
		{"with single dash", "-w", true},
		{"uppercase", "WATCH", true},
		{"mixed case", "Follow", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsStreamingFlag(tt.flagName); got != tt.want {
				t.Errorf("IsStreamingFlag(%q) = %v, want %v", tt.flagName, got, tt.want)
			}
		})
	}
}

func TestParseAndValidateCommand_SecurityAllowlist(t *testing.T) {
	tests := []struct {
		name        string
		command     string
		wantErr     bool
		expectedErr error
	}{
		{
			name: "valid read-only get with allowed flags",
			command: `kubectl get pods -n default -l "app=nginx" ` +
				`--field-selector=status.phase=Running --output=json --show-labels -A`,
			wantErr: false,
		},
		{
			name:    "valid logs with negative tail count",
			command: "kubectl logs nginx -c sidecar --tail=-1 --since=10m --timestamps --previous",
			wantErr: false,
		},
		{
			name:    "valid oc get with label columns and sort-by",
			command: "oc get routes -n openshift-ingress -L host --sort-by=.metadata.name --no-headers",
			wantErr: false,
		},
		{
			name:    "valid boolean flag explicit false",
			command: "kubectl get pods --show-labels=false",
			wantErr: false,
		},
		{
			name:    "valid short boolean flag before resource name",
			command: "kubectl get -A pods",
			wantErr: false,
		},
		{
			name:    "valid long boolean flag before resource name",
			command: "kubectl get --show-labels pods",
			wantErr: false,
		},
		{
			name:    "valid short value flag using equals syntax",
			command: "kubectl get pods -n=kube-system -o=yaml",
			wantErr: false,
		},
		{
			name:        "reject short boolean flag value smuggling impersonation",
			command:     "kubectl get pods -A=--as=system:admin",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:    "valid logs with space-separated negative tail count",
			command: "kubectl logs nginx --tail -1",
			wantErr: false,
		},
		{
			name:    "valid jsonpath output format without local file",
			command: "kubectl get pods -o jsonpath={.items[0].metadata.name}",
			wantErr: false,
		},
		{
			name:        "reject file-backed custom-columns-file output",
			command:     "kubectl get pods -o=custom-columns-file=/etc/passwd",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject file-backed go-template-file output",
			command:     "kubectl get pods --output=go-template-file=/etc/passwd",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject file-backed jsonpath-file output",
			command:     "kubectl get pods --output jsonpath-file=/etc/passwd",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject conflicting boolean spellings",
			command:     "kubectl get pods -A --all-namespaces=false",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject conflicting repeated boolean flag",
			command:     "kubectl get pods --show-labels --show-labels=false",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:    "valid root help flag",
			command: "kubectl --help",
			wantErr: false,
		},
		{
			name:        "reject non-help flag without subcommand",
			command:     "kubectl --all-namespaces",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject impersonation --as",
			command:     "kubectl get secrets -A --as=system:admin",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject impersonation --as-group space separated",
			command:     "kubectl get secrets -A --as-group system:masters",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject impersonation --as-uid",
			command:     "kubectl get pods --as-uid=0",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject boolean flag value smuggling impersonation",
			command:     "kubectl get pods --show-labels=--as=system:admin",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject boolean flag value smuggling short flag",
			command:     "kubectl get pods --all-namespaces=-s=https://evil.example",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject valued flag with flag-shaped value",
			command:     "kubectl get pods --namespace=--as=system:admin",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject non-numeric negative tail smuggling",
			command:     "kubectl logs nginx --tail=-s",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject transport flags --server and -s",
			command:     "kubectl get pods --server=https://attacker.example:6443 --insecure-skip-tls-verify",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject short -s transport override",
			command:     "kubectl get pods -s https://attacker.example:6443",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject credential override --token",
			command:     "kubectl get secrets --token=eyJhbGciOiJIUzI1NiJ9.payload.sig",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject kubeconfig identity switches --context --user --cluster --kubeconfig",
			command:     "kubectl get pods --context=admin --kubeconfig=/tmp/evil",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject --raw path bypass",
			command:     "kubectl get --raw=/api/v1/secrets",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject verbosity flag -v",
			command:     "kubectl get pods -v=9",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject unknown arbitrary flag by default deny",
			command:     "kubectl get pods --dry-run=server",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject dash-prefixed positional arg after double-dash",
			command:     "kubectl get pods -- --as=system:admin",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
		{
			name:        "reject value flag passed as trailing boolean without value",
			command:     "kubectl get pods -n",
			wantErr:     true,
			expectedErr: ErrCommandNotPermitted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := ParseCommand(tt.command)
			if err != nil {
				t.Fatalf("ParseCommand(%q) unexpected error = %v", tt.command, err)
			}
			err = ValidateCommand(parsed)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateCommand() error = %v, wantErr %v (parsed=%+v)", err, tt.wantErr, parsed)
				return
			}
			if tt.wantErr && !errors.Is(err, tt.expectedErr) {
				t.Errorf("ValidateCommand() error = %v, want %v", err, tt.expectedErr)
			}
		})
	}
}
