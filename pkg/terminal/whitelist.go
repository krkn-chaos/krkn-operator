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

// Package terminal provides command validation and whitelisting for kubectl/oc commands
package terminal

import (
	"errors"
	"strings"
)

// Custom error types for better error handling
var (
	// ErrCommandNotFound is returned when command is not kubectl or oc
	ErrCommandNotFound = errors.New("command_not_found")

	// ErrCommandNotPermitted is returned when subcommand or flag is not allowed
	ErrCommandNotPermitted = errors.New("command_not_permitted")
)

// BlockedFlags defines flags that enable streaming or watch modes
// These are blocked in v1 because they require WebSocket/SSE support
// NOTE: This is kept for backward compatibility, use BlockedFlagsSpec for the canonical list
var BlockedFlags = []string{
	"watch",
	"w",
	"follow",
	"f",
	"watch-only",
}

// ValidateCommand validates that a command is safe to execute (read-only)
// Returns an error if the command, subcommand, args, flags, or values are not permitted
func ValidateCommand(cmd *ParsedCommand) error {
	if cmd == nil || !IsCommandAllowed(cmd.Command) {
		return ErrCommandNotFound
	}

	if cmd.Subcommand == "" {
		// Bare "kubectl" / "oc" only permits help with no subcommand-like positionals or value flags.
		if len(cmd.Args) > 0 || len(cmd.Flags) > 0 {
			return ErrCommandNotPermitted
		}
		for _, flag := range cmd.BooleanFlags {
			if flag != "h" && flag != "help" {
				return ErrCommandNotPermitted
			}
		}
		return nil
	}

	// Validate subcommand is in whitelist for this command
	if !IsSubcommandAllowed(cmd.Command, cmd.Subcommand) {
		return ErrCommandNotPermitted
	}

	for _, arg := range cmd.Args {
		if !isSafePositionalArg(arg) {
			return ErrCommandNotPermitted
		}
	}

	seenBooleanCanonical := make(map[string]struct{}, len(cmd.BooleanFlags))
	for _, flag := range cmd.BooleanFlags {
		if isExplicitlyBlockedFlag(flag) {
			return ErrCommandNotPermitted
		}
		if _, ok := AllowedBooleanFlags[flag]; !ok {
			return ErrCommandNotPermitted
		}
		canon := canonicalFlagName(flag)
		if _, dup := seenBooleanCanonical[canon]; dup {
			return ErrCommandNotPermitted
		}
		seenBooleanCanonical[canon] = struct{}{}
	}

	seenValueCanonical := make(map[string]struct{}, len(cmd.Flags))
	for flag, value := range cmd.Flags {
		if isExplicitlyBlockedFlag(flag) {
			return ErrCommandNotPermitted
		}
		_, isValueFlag := AllowedValueFlags[flag]
		_, isBoolFlag := AllowedBooleanFlags[flag]
		if !isValueFlag && !isBoolFlag {
			return ErrCommandNotPermitted
		}
		canon := canonicalFlagName(flag)
		if _, conflict := seenBooleanCanonical[canon]; conflict {
			return ErrCommandNotPermitted
		}
		if _, dup := seenValueCanonical[canon]; dup {
			return ErrCommandNotPermitted
		}
		seenValueCanonical[canon] = struct{}{}

		// Boolean flags must never accept arbitrary values such as "--show-labels=--as=system:admin".
		if isBoolFlag && !isValueFlag {
			if value != "true" && value != "false" {
				return ErrCommandNotPermitted
			}
			continue
		}
		if !isSafeFlagValue(flag, value) {
			return ErrCommandNotPermitted
		}
	}

	return nil
}

func canonicalFlagName(flag string) string {
	if canon, ok := CanonicalFlagAliases[flag]; ok {
		return canon
	}
	return flag
}

func isExplicitlyBlockedFlag(flag string) bool {
	if _, blocked := SecurityBlockedFlags[flag]; blocked {
		return true
	}
	for _, blockedFlag := range BlockedFlags {
		if flag == blockedFlag {
			return true
		}
	}
	return false
}

func isSafePositionalArg(arg string) bool {
	trimmed := strings.TrimSpace(arg)
	if trimmed == "" || strings.HasPrefix(trimmed, "-") {
		return false
	}
	return !strings.ContainsAny(arg, "\x00\r\n")
}

func isSafeFlagValue(flag, value string) bool {
	if strings.ContainsAny(value, "\x00\r\n") {
		return false
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	if canonicalFlagName(flag) == "output" {
		return isAllowedOutputFormat(trimmed)
	}
	if strings.HasPrefix(trimmed, "-") {
		// kubectl logs allows negative line counts such as --tail=-1.
		if flag == "tail" && isNegativeInteger(trimmed) {
			return true
		}
		return false
	}
	return true
}

func isAllowedOutputFormat(value string) bool {
	switch value {
	case "json", "yaml", "wide", "name":
		return true
	}
	// Reject file-backed formats such as custom-columns-file, go-template-file, and jsonpath-file.
	for _, prefix := range []string{"custom-columns=", "go-template=", "jsonpath="} {
		if strings.HasPrefix(value, prefix) && len(value) > len(prefix) {
			return true
		}
	}
	return false
}

func isNegativeInteger(s string) bool {
	if len(s) < 2 || s[0] != '-' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// IsStreamingFlag checks if a flag name indicates streaming behavior
func IsStreamingFlag(flagName string) bool {
	// Remove all leading dashes and convert to lowercase
	normalized := strings.ToLower(strings.TrimLeft(flagName, "-"))
	for _, blocked := range BlockedFlags {
		if normalized == blocked {
			return true
		}
	}
	return false
}
