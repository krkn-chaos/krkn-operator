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

// Package terminal provides command parsing and validation for kubectl/oc terminal commands
package terminal

import (
	"fmt"
	"strings"
)

// ParsedCommand represents a parsed kubectl/oc command
type ParsedCommand struct {
	// Command is either "kubectl" or "oc"
	Command string

	// Subcommand is the kubectl subcommand (e.g., "get", "describe")
	Subcommand string

	// Args are positional arguments (e.g., ["pods", "nginx"])
	Args []string

	// Flags are named flags with values (e.g., {"namespace": "default", "output": "yaml"})
	Flags map[string]string

	// BooleanFlags are flags without values (e.g., ["all-namespaces", "show-labels"])
	BooleanFlags []string
}

// ParseCommand parses a command string into a structured ParsedCommand
// Example: "kubectl get pods -n default --output=yaml --all-namespaces"
func ParseCommand(cmdString string) (*ParsedCommand, error) {
	if cmdString == "" {
		return nil, fmt.Errorf("command string cannot be empty")
	}

	// Tokenize the command string (handles quoted strings)
	tokens, err := tokenize(cmdString)
	if err != nil {
		return nil, fmt.Errorf("failed to tokenize command: %w", err)
	}

	if len(tokens) == 0 {
		return nil, fmt.Errorf("no tokens found in command")
	}

	cmd := &ParsedCommand{
		Flags:        make(map[string]string),
		Args:         []string{},
		BooleanFlags: []string{},
	}

	// First token is the command (kubectl or oc)
	cmd.Command = tokens[0]

	// Second token is the subcommand unless it is a flag (e.g. "kubectl --help" or bare "kubectl").
	i := 1
	if len(tokens) >= 2 && !strings.HasPrefix(tokens[1], "-") {
		cmd.Subcommand = tokens[1]
		i = 2
	}

	// Parse remaining tokens as args or flags
	for i < len(tokens) {
		token := tokens[i]

		switch {
		case token == "--":
			// Preserve end-of-options and trailing tokens as positional arguments so
			// ValidateCommand can reject dash-prefixed smuggling attempts explicitly.
			cmd.Args = append(cmd.Args, tokens[i:]...)
			return cmd, nil
		case strings.HasPrefix(token, "--"):
			i = consumeParsedFlag(cmd, tokens, i, parseLongFlag)
		case strings.HasPrefix(token, "-") && len(token) > 1:
			i = consumeParsedFlag(cmd, tokens, i, parseShortFlag)
		default:
			// Positional argument
			cmd.Args = append(cmd.Args, token)
			i++
		}
	}

	return cmd, nil
}

func consumeParsedFlag(
	cmd *ParsedCommand,
	tokens []string,
	index int,
	parseFn func(string) (string, string, bool),
) int {
	flagName, flagValue, hasValue := parseFn(tokens[index])
	_, isKnownBool := AllowedBooleanFlags[flagName]

	switch {
	case hasValue:
		cmd.Flags[flagName] = flagValue
		return index + 1
	case !isKnownBool && !IsStreamingFlag(flagName) &&
		index+1 < len(tokens) &&
		(!strings.HasPrefix(tokens[index+1], "-") || (flagName == "tail" && isNegativeInteger(tokens[index+1]))):
		cmd.Flags[flagName] = tokens[index+1]
		return index + 2
	default:
		cmd.BooleanFlags = append(cmd.BooleanFlags, flagName)
		return index + 1
	}
}

// tokenize splits a command string into tokens, respecting quoted strings
// Example: `kubectl get "my pod" -n default` -> ["kubectl", "get", "my pod", "-n", "default"]
func tokenize(s string) ([]string, error) {
	var tokens []string
	var current strings.Builder
	inQuote := false
	quoteChar := rune(0)

	for _, r := range s {
		switch {
		case r == '"' || r == '\'':
			if !inQuote {
				// Start of quoted string
				inQuote = true
				quoteChar = r
			} else if r == quoteChar {
				// End of quoted string
				inQuote = false
				quoteChar = 0
			} else {
				// Different quote char inside quote
				current.WriteRune(r)
			}

		case r == ' ' || r == '\t':
			if inQuote {
				// Space inside quote is literal
				current.WriteRune(r)
			} else if current.Len() > 0 {
				// End of token
				tokens = append(tokens, current.String())
				current.Reset()
			}

		default:
			current.WriteRune(r)
		}
	}

	// Check for unclosed quote after processing all characters
	// This must be done outside the loop because 'range' over a string
	// iterates by rune, and index i is the byte offset (not character index)
	// If the last character is multi-byte (e.g., emoji), i will never equal len(s)-1
	if inQuote {
		return nil, fmt.Errorf("unclosed quote in command")
	}

	// Add final token if any
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}

	return tokens, nil
}

// parseLongFlag parses a long flag (--flag or --flag=value)
// Returns: flagName, flagValue, hasValue
func parseLongFlag(flag string) (string, string, bool) {
	return parseFlagAssignment(strings.TrimPrefix(flag, "--"))
}

// parseShortFlag parses a short flag (-f or -f=value)
// Returns: flagName, flagValue, hasValue
func parseShortFlag(flag string) (string, string, bool) {
	return parseFlagAssignment(strings.TrimPrefix(flag, "-"))
}

func parseFlagAssignment(flag string) (string, string, bool) {
	if idx := strings.Index(flag, "="); idx != -1 {
		return flag[:idx], flag[idx+1:], true
	}
	return flag, "", false
}
