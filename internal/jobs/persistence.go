package jobs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"mochil/internal/statefile"
)

const persistentStateVersion = 1

type persistentState struct {
	Version int     `json:"version"`
	States  []State `json:"states"`
}

func (p *Pool) loadPersistent() error {
	if p.persistPath == "" {
		return nil
	}
	file, err := os.Open(p.persistPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read job state: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("inspect job state: %w", err)
	}
	if info.Size() > 4<<20 {
		return errors.New("job state exceeds the 4 MiB limit")
	}
	data := make([]byte, info.Size())
	if _, err = io.ReadFull(file, data); err != nil {
		return fmt.Errorf("read job state: %w", err)
	}
	var stored persistentState
	if json.Unmarshal(data, &stored) != nil || stored.Version != persistentStateVersion {
		return errors.New("job state is malformed or uses an unsupported version")
	}
	now := time.Now().UTC()
	start := max(0, len(stored.States)-p.history)
	seen := make(map[string]bool, len(stored.States)-start)
	for _, state := range stored.States[start:] {
		if state.Key == "" || len(state.Key) > 512 || state.QueuedAt.IsZero() || state.ProgressCurrent < 0 || state.ProgressTotal < 0 || state.ProgressTotal > 0 && state.ProgressCurrent > state.ProgressTotal || len(state.ProgressMessage) > maximumProgressMessageBytes || len(state.Error) > maximumStateErrorBytes || seen[state.Key] {
			return errors.New("job state contains an invalid entry")
		}
		seen[state.Key] = true
		if state.Status == "queued" || state.Status == "running" {
			state.Status = "failed"
			state.FinishedAt = &now
			state.Error = "job interrupted by process restart"
		}
		if state.Status != "ready" && state.Status != "failed" && state.Status != "canceled" {
			return errors.New("job state contains an invalid status")
		}
		completion := &completion{done: make(chan struct{}), state: state}
		close(completion.done)
		p.states[state.Key] = state
		p.done[state.Key] = completion
		p.order = append(p.order, state.Key)
	}
	return p.persistLocked()
}

func (p *Pool) persistLocked() error {
	if p.persistPath == "" {
		return nil
	}
	states := make([]State, 0, len(p.order))
	for _, key := range p.order {
		if state, ok := p.states[key]; ok {
			states = append(states, state)
		}
	}
	// Streamed through the shared helper rather than marshalled to a buffer first: the encode goes
	// straight into the temp file, so a large pool costs one write, not a full in-memory copy too.
	if err := statefile.Write(p.persistPath, statefile.WriteOptions{
		Prefix:   ".jobs-*",
		DirPerm:  0o750,
		FilePerm: 0o600,
	}, func(writer *os.File) error {
		return json.NewEncoder(writer).Encode(persistentState{Version: persistentStateVersion, States: states})
	}); err != nil {
		return fmt.Errorf("save job state: %w", err)
	}
	return nil
}
