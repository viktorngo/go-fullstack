package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
)

const (
	harnessSettings = ".claude/settings.json"
	harnessClaudeMD = "CLAUDE.md"
	// harnessImport is the line that loads the kit's instructions.
	harnessImport = "@.claude/agent-harness/instructions/project.md"
)

// installHarness adapts the harness files to what the project already has.
// An existing CLAUDE.md is kept, and existing Claude Code settings are merged,
// instead of colliding.
func installHarness(root *os.Root, files map[string][]byte) ([]rewrite, error) {
	if _, err := root.Lstat(harnessClaudeMD); err == nil {
		delete(files, harnessClaudeMD)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	existing, err := root.ReadFile(harnessSettings)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	merged, err := mergeHarnessSettings(existing, files[harnessSettings])
	if err != nil {
		return nil, err
	}
	delete(files, harnessSettings)
	if bytes.Equal(merged, existing) {
		return nil, nil
	}
	return []rewrite{{name: harnessSettings, old: existing, next: merged}}, nil
}

// importsHarness reports whether the project's CLAUDE.md loads the kit's
// instructions.
func importsHarness(root *os.Root) bool {
	content, err := root.ReadFile(harnessClaudeMD)
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(content)) {
		if strings.TrimSpace(line) == harnessImport {
			return true
		}
	}
	return false
}

// mergeHarnessSettings adds the kit's hook groups that existing lacks. A group
// is installed when its event already runs all its commands. Everything
// else keeps its value and order, and settings with nothing to add are
// returned unchanged.
func mergeHarnessSettings(existing, kit []byte) ([]byte, error) {
	settings, err := decodeObject(existing)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", harnessSettings, err)
	}
	kitSettings, err := decodeObject(kit)
	if err != nil {
		return nil, fmt.Errorf("harness settings: %w", err)
	}
	kitHooks, err := decodeObject(kitSettings.get("hooks"))
	if err != nil {
		return nil, fmt.Errorf("harness settings: hooks: %w", err)
	}
	var hooks jsonObject
	if current := settings.get("hooks"); current != nil {
		if hooks, err = decodeObject(current); err != nil {
			return nil, fmt.Errorf("%s: hooks: %w", harnessSettings, err)
		}
	}
	changed := false
	for _, event := range kitHooks {
		var groups []json.RawMessage
		if current := hooks.get(event.key); current != nil {
			if err := json.Unmarshal(current, &groups); err != nil {
				return nil, fmt.Errorf("%s: hooks.%s: %w", harnessSettings, event.key, err)
			}
		}
		var installed []string
		for _, group := range groups {
			commands, err := hookCommands(group)
			if err != nil {
				return nil, fmt.Errorf("%s: hooks.%s: %w", harnessSettings, event.key, err)
			}
			installed = append(installed, commands...)
		}
		var kitGroups []json.RawMessage
		if err := json.Unmarshal(event.value, &kitGroups); err != nil {
			return nil, fmt.Errorf("harness settings: hooks.%s: %w", event.key, err)
		}
		before := len(groups)
		for _, group := range kitGroups {
			commands, err := hookCommands(group)
			if err != nil {
				return nil, fmt.Errorf("harness settings: hooks.%s: %w", event.key, err)
			}
			if slices.ContainsFunc(commands, func(command string) bool { return !slices.Contains(installed, command) }) {
				groups = append(groups, group)
			}
		}
		if len(groups) > before {
			changed = true
			hooks.set(event.key, joinJSON('[', groups, ']'))
		}
	}
	if !changed {
		return existing, nil
	}
	settings.set("hooks", hooks.encode())
	var out bytes.Buffer
	if err := json.Indent(&out, settings.encode(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

func hookCommands(group json.RawMessage) ([]string, error) {
	var value struct {
		Hooks []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(group, &value); err != nil {
		return nil, err
	}
	var commands []string
	for _, hook := range value.Hooks {
		commands = append(commands, hook.Command)
	}
	return commands, nil
}

// jsonObject is a JSON object that keeps its key order and raw values.
type jsonObject []jsonMember

type jsonMember struct {
	key   string
	value json.RawMessage
}

func decodeObject(data []byte) (jsonObject, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if token != json.Delim('{') {
		return nil, errors.New("expected a JSON object")
	}
	var object jsonObject
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		object = append(object, jsonMember{key.(string), value})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the JSON object")
	}
	return object, nil
}

func (o jsonObject) get(key string) json.RawMessage {
	for _, member := range slices.Backward(o) {
		if member.key == key {
			return member.value
		}
	}
	return nil
}

func (o *jsonObject) set(key string, value json.RawMessage) {
	for i := range slices.Backward(*o) {
		if (*o)[i].key == key {
			(*o)[i].value = value
			return
		}
	}
	*o = append(*o, jsonMember{key, value})
}

func (o jsonObject) encode() json.RawMessage {
	members := make([]json.RawMessage, 0, len(o))
	for _, member := range o {
		var key bytes.Buffer
		encoder := json.NewEncoder(&key)
		encoder.SetEscapeHTML(false)
		// A string always encodes.
		_ = encoder.Encode(member.key)
		members = append(members, append(append(bytes.TrimSpace(key.Bytes()), ':'), member.value...))
	}
	return joinJSON('{', members, '}')
}

func joinJSON(first byte, items []json.RawMessage, last byte) json.RawMessage {
	out := []byte{first}
	for i, item := range items {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, item...)
	}
	return append(out, last)
}
