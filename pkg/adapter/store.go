package adapter

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// EnvStatePath allows overriding the default state file path across hooks and watchers.
const EnvStatePath = "TERM_PET_STATE"

// MaxStateFileBytes protects `term-pet watch` from reading oversized files.
const MaxStateFileBytes = 64 * 1024

// DefaultStatePath resolves the shared state file location:
//  1. $TERM_PET_STATE (if set)
//  2. $XDG_CACHE_HOME/term-pet/state.json (if set)
//  3. ~/.cache/term-pet/state.json
//  4. <os.TempDir>/term-pet-state.json (fallback)
func DefaultStatePath() string {
	if env := strings.TrimSpace(os.Getenv(EnvStatePath)); env != "" {
		return env
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, "term-pet", "state.json")
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".cache", "term-pet", "state.json")
	}
	return filepath.Join(os.TempDir(), "term-pet-state.json")
}

// ReadEvent reads and sanitizes a canonical Event from path (also accepting raw
// agy/claude/gemini/codex JSON snapshots if a user writes them directly).
func ReadEvent(path string) (Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return Event{}, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, MaxStateFileBytes+1))
	if err != nil {
		return Event{}, fmt.Errorf("read state file: %w", err)
	}
	if len(data) > MaxStateFileBytes {
		return Event{}, fmt.Errorf("state file exceeds %d bytes", MaxStateFileBytes)
	}

	// Fast path: canonical Event emitted by `term-pet emit`.
	var ev Event
	if err := json.Unmarshal(data, &ev); err == nil && ev.Version > 0 && ev.State.IsValid() {
		ev.Sanitize()
		return ev, nil
	}

	// Fallback: normalize raw CLI snapshot/hook JSON directly.
	info, statErr := f.Stat()
	var ts = ev.UpdatedAt
	if statErr == nil {
		ts = info.ModTime().UTC()
	}
	return Normalize(SourceAuto, data, ts)
}

// WriteEventAtomic persists ev to path using write-temp + rename so concurrent
// `term-pet watch` readers never observe partial or truncated JSON.
func WriteEventAtomic(path string, ev Event) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("state file path is empty")
	}
	ev.Sanitize()

	// Reconcile edge-triggered subagent deltas with existing state if present.
	if ev.subagentDelta != 0 {
		if prev, err := ReadEvent(path); err == nil {
			ev = ev.MergeWithPrevious(&prev)
		}
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create state dir %s: %w", dir, err)
	}

	payload, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}
	payload = append(payload, '\n')

	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("chmod temp state file: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp state file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("rename state file: %w", err)
	}
	return nil
}
