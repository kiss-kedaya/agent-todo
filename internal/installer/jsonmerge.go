package installer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

func readJSONObject(path string) (obj map[string]any, raw []byte, existed bool, mode os.FileMode, err error) {
	info, statErr := os.Stat(path)
	if os.IsNotExist(statErr) {
		return map[string]any{}, nil, false, 0, nil
	}
	if statErr != nil {
		return nil, nil, false, 0, fmt.Errorf("stat %s: %w", path, statErr)
	}
	if info.IsDir() {
		return nil, nil, false, 0, fmt.Errorf("%s is a directory", path)
	}

	raw, err = os.ReadFile(path)
	if err != nil {
		return nil, nil, true, info.Mode(), fmt.Errorf("read %s: %w", path, err)
	}

	clean := bytes.TrimSpace(bytes.TrimPrefix(raw, utf8BOM))
	if len(clean) == 0 {
		return nil, nil, true, info.Mode(), fmt.Errorf("malformed JSON in %s: file is empty", path)
	}

	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, nil, true, info.Mode(), fmt.Errorf("malformed JSON in %s: %w", path, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, nil, true, info.Mode(), fmt.Errorf("malformed JSON in %s: unexpected trailing content", path)
	}

	m, ok := parsed.(map[string]any)
	if !ok || m == nil {
		return nil, nil, true, info.Mode(), fmt.Errorf("malformed JSON in %s: root must be a JSON object", path)
	}
	return m, raw, true, info.Mode(), nil
}

func marshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mergeMCPServer(root map[string]any, entry map[string]any, path string) error {
	servers, err := ensureSubObject(root, "mcpServers", path)
	if err != nil {
		return err
	}
	servers[ServerKey] = entry
	return nil
}

func removeMCPServer(root map[string]any, path string) (bool, error) {
	raw, exists := root["mcpServers"]
	if !exists || raw == nil {
		return false, nil
	}
	servers, ok := raw.(map[string]any)
	if !ok {
		return false, fmt.Errorf("malformed JSON in %s: mcpServers must be an object", path)
	}
	if _, found := servers[ServerKey]; !found {
		return false, nil
	}
	delete(servers, ServerKey)
	return true, nil
}

func mergeMatcherHook(root map[string]any, eventName, matcher string, hookEntry map[string]any, path string) error {
	hooksObj, err := ensureSubObject(root, "hooks", path)
	if err != nil {
		return err
	}

	entries, err := getHookSlice(hooksObj, eventName, path)
	if err != nil {
		return err
	}

	filtered, _ := filterMatcherEntries(entries)
	filtered = append(filtered, map[string]any{
		"matcher": matcher,
		"hooks":   []any{hookEntry},
	})
	hooksObj[eventName] = filtered
	return nil
}

func removeMatcherHook(root map[string]any, eventName, path string) (bool, error) {
	rawHooks, exists := root["hooks"]
	if !exists || rawHooks == nil {
		return false, nil
	}
	hooksObj, ok := rawHooks.(map[string]any)
	if !ok {
		return false, fmt.Errorf("malformed JSON in %s: hooks must be an object", path)
	}
	entries, err := getHookSlice(hooksObj, eventName, path)
	if err != nil {
		return false, err
	}
	if len(entries) == 0 {
		return false, nil
	}
	filtered, removed := filterMatcherEntries(entries)
	if !removed {
		return false, nil
	}
	if len(filtered) == 0 {
		delete(hooksObj, eventName)
	} else {
		hooksObj[eventName] = filtered
	}
	return true, nil
}

func filterMatcherEntries(entries []any) ([]any, bool) {
	out := make([]any, 0, len(entries))
	removedAny := false
	for _, rawEntry := range entries {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			out = append(out, rawEntry)
			continue
		}
		rawSub, hasSub := entry["hooks"]
		subList, okSub := rawSub.([]any)
		if !hasSub || !okSub {
			out = append(out, rawEntry)
			continue
		}

		keptSub := make([]any, 0, len(subList))
		removedFromEntry := false
		for _, rawHook := range subList {
			if isOurHookEntry(rawHook) {
				removedFromEntry = true
				removedAny = true
				continue
			}
			keptSub = append(keptSub, rawHook)
		}
		if removedFromEntry && len(keptSub) == 0 {
			continue
		}
		if removedFromEntry {
			cloned := make(map[string]any, len(entry))
			for k, v := range entry {
				cloned[k] = v
			}
			cloned["hooks"] = keptSub
			out = append(out, cloned)
		} else {
			out = append(out, rawEntry)
		}
	}
	return out, removedAny
}

func mergeAntigravityHook(root map[string]any, cmd string) {
	root[HookGroupKey] = map[string]any{
		"enabled": true,
		"PreInvocation": []any{
			map[string]any{
				"type":    "command",
				"command": cmd,
				"timeout": 5,
			},
		},
	}
}

func removeAntigravityHook(root map[string]any) bool {
	if _, exists := root[HookGroupKey]; !exists {
		return false
	}
	delete(root, HookGroupKey)
	return true
}

func mergeCursorHooks(root map[string]any, cliBin string, path string) error {
	if _, hasVer := root["version"]; !hasVer {
		root["version"] = 1
	}
	hooksObj, err := ensureSubObject(root, "hooks", path)
	if err != nil {
		return err
	}

	events := []string{"sessionStart", "beforeSubmitPrompt"}
	for _, ev := range events {
		entries, err := getHookSlice(hooksObj, ev, path)
		if err != nil {
			return err
		}
		filtered, _ := filterFlatEntries(entries)
		filtered = append(filtered, map[string]any{
			"command": formatHookCommand(cliBin, ClientCursor, ev),
			"timeout": 5,
		})
		hooksObj[ev] = filtered
	}
	return nil
}

func removeCursorHooks(root map[string]any, path string) (bool, error) {
	rawHooks, exists := root["hooks"]
	if !exists || rawHooks == nil {
		return false, nil
	}
	hooksObj, ok := rawHooks.(map[string]any)
	if !ok {
		return false, fmt.Errorf("malformed JSON in %s: hooks must be an object", path)
	}
	removedAny := false
	for _, ev := range []string{"sessionStart", "beforeSubmitPrompt"} {
		entries, err := getHookSlice(hooksObj, ev, path)
		if err != nil {
			return false, err
		}
		if len(entries) == 0 {
			continue
		}
		filtered, removed := filterFlatEntries(entries)
		if removed {
			removedAny = true
			if len(filtered) == 0 {
				delete(hooksObj, ev)
			} else {
				hooksObj[ev] = filtered
			}
		}
	}
	return removedAny, nil
}

func filterFlatEntries(entries []any) ([]any, bool) {
	out := make([]any, 0, len(entries))
	removed := false
	for _, rawEntry := range entries {
		if isOurHookEntry(rawEntry) {
			removed = true
			continue
		}
		out = append(out, rawEntry)
	}
	return out, removed
}

func ensureSubObject(parent map[string]any, key, path string) (map[string]any, error) {
	raw, exists := parent[key]
	if !exists || raw == nil {
		m := map[string]any{}
		parent[key] = m
		return m, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("malformed JSON in %s: %q must be an object", path, key)
	}
	return m, nil
}

func getHookSlice(hooksObj map[string]any, eventName, path string) ([]any, error) {
	raw, exists := hooksObj[eventName]
	if !exists || raw == nil {
		return []any{}, nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("malformed JSON in %s: hooks.%s must be an array", path, eventName)
	}
	return arr, nil
}

func isOurHookEntry(raw any) bool {
	m, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	if name, ok := m["name"].(string); ok && name == HookGroupKey {
		return true
	}
	if cmd, ok := m["command"].(string); ok {
		return isOurHookCommand(cmd)
	}
	return false
}

func isOurHookCommand(cmd string) bool {
	lower := strings.ToLower(strings.TrimSpace(cmd))
	if lower == "" {
		return false
	}
	if strings.Contains(lower, "todo-hook") {
		return true
	}
	return strings.Contains(lower, "todo-cli") && strings.Contains(lower, "hook")
}

func formatHookCommand(cliBin string, client Client, event string) string {
	quoted := quoteCommandPath(cliBin)
	if event != "" {
		return fmt.Sprintf("%s hook --client %s --event %s", quoted, client, event)
	}
	return fmt.Sprintf("%s hook --client %s", quoted, client)
}

func quoteCommandPath(p string) string {
	escaped := strings.ReplaceAll(p, `"`, `\"`)
	return `"` + escaped + `"`
}

func writeFileAtomicWithBackup(path string, newData []byte, existed bool, origData []byte, mode os.FileMode, defaultMode os.FileMode, noBackup, dryRun bool) (FileAction, string, error) {
	if existed && bytes.Equal(origData, newData) {
		return ActionUnchanged, "", nil
	}

	action := ActionCreate
	if existed {
		action = ActionUpdate
	}

	var backupPath string
	if existed && !noBackup {
		backupPath = nextBackupPath(path, time.Now().UTC())
	}

	if dryRun {
		return action, backupPath, nil
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", fmt.Errorf("mkdir %s: %w", dir, err)
	}

	if existed && !noBackup {
		perm := mode
		if perm == 0 {
			perm = defaultMode
		}
		if err := writeAtomic(backupPath, origData, perm); err != nil {
			return "", "", fmt.Errorf("create backup %s: %w", backupPath, err)
		}
	}

	perm := defaultMode
	if existed && mode != 0 {
		perm = mode
	}
	if err := writeAtomic(path, newData, perm); err != nil {
		return "", "", err
	}
	return action, backupPath, nil
}

func nextBackupPath(path string, now time.Time) string {
	stamp := now.Format("20060102T150405Z")
	base := fmt.Sprintf("%s.%s.bak", path, stamp)
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return base
	}
	for i := 1; i < 1000; i++ {
		cand := fmt.Sprintf("%s.%s.%d.bak", path, stamp, i)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return fmt.Sprintf("%s.%s.%d.bak", path, stamp, now.UnixNano())
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".todo-install-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmpPath, path, err)
	}
	cleanup = false
	return nil
}
