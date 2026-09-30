package game

import (
	"errors"
	"fmt"
)

const (
	MaxPresentationArtifactBytes = 16 << 20
	MaxPresentationArtifactCount = 64
	MaxPresentationBytesTotal    = 32 << 20
)

var (
	ErrPresentationArtifactNotFound = errors.New("presentation artifact not found")
	ErrPresentationArtifactLimit    = errors.New("presentation artifact limit exceeded")
)

type PresentationArtifact struct {
	Sequence      uint64  `json:"sequence"`
	Kind          string  `json:"kind"`
	ActionNumber  uint64  `json:"action_number,omitempty"`
	StateRevision uint64  `json:"state_revision"`
	MIMEType      string  `json:"mime_type"`
	Data          []byte  `json:"data"`
	Loop          bool    `json:"loop,omitempty"`
	Volume        float64 `json:"volume,omitempty"`
}

type PresentationArtifactSummary struct {
	Sequence      uint64  `json:"sequence"`
	Kind          string  `json:"kind"`
	ActionNumber  uint64  `json:"action_number,omitempty"`
	StateRevision uint64  `json:"state_revision"`
	MIMEType      string  `json:"mime_type"`
	Bytes         int     `json:"bytes"`
	Loop          bool    `json:"loop,omitempty"`
	Volume        float64 `json:"volume,omitempty"`
}

type PresentationArtifactPersistError struct {
	Sequence uint64
	Cause    error
}

func (e *PresentationArtifactPersistError) Error() string {
	return fmt.Sprintf("presentation artifact %d was accepted in memory but its save could not be persisted: %v", e.Sequence, e.Cause)
}

func (e *PresentationArtifactPersistError) Unwrap() error {
	return e.Cause
}

func (e *Engine) AddPresentationArtifact(gameID string, stateRevision uint64, mimeType string, data []byte, loop bool, volume float64) (PresentationArtifactSummary, error) {
	if !supportedPresentationMIME(mimeType) {
		return PresentationArtifactSummary{}, fmt.Errorf("unsupported presentation MIME type %q", mimeType)
	}
	if len(data) == 0 || len(data) > MaxPresentationArtifactBytes {
		return PresentationArtifactSummary{}, fmt.Errorf("presentation artifact size must be between 1 byte and %d bytes", MaxPresentationArtifactBytes)
	}
	if volume < 0 || volume > 1 {
		return PresentationArtifactSummary{}, errors.New("presentation volume must be between 0 and 1")
	}
	instance, err := e.game(gameID)
	if err != nil {
		return PresentationArtifactSummary{}, err
	}
	instance.actionMu.Lock()
	instance.mu.Lock()
	if stateRevision == 0 || stateRevision != instance.stateRevision {
		currentRevision := instance.stateRevision
		instance.mu.Unlock()
		instance.actionMu.Unlock()
		return PresentationArtifactSummary{}, fmt.Errorf("presentation artifact is for state revision %d, but the current revision is %d", stateRevision, currentRevision)
	}
	if len(instance.presentationArtifacts) >= MaxPresentationArtifactCount {
		instance.mu.Unlock()
		instance.actionMu.Unlock()
		return PresentationArtifactSummary{}, ErrPresentationArtifactLimit
	}
	var totalBytes int
	for _, artifact := range instance.presentationArtifacts {
		totalBytes += len(artifact.Data)
	}
	if totalBytes+len(data) > MaxPresentationBytesTotal {
		instance.mu.Unlock()
		instance.actionMu.Unlock()
		return PresentationArtifactSummary{}, ErrPresentationArtifactLimit
	}
	var actionNumber uint64
	if len(instance.actions) > 0 {
		actionNumber = instance.actions[len(instance.actions)-1].ActionNumber
	}
	artifact := PresentationArtifact{
		Sequence:      uint64(len(instance.presentationArtifacts) + 1),
		Kind:          "media",
		ActionNumber:  actionNumber,
		StateRevision: stateRevision,
		MIMEType:      mimeType,
		Data:          append([]byte(nil), data...),
		Loop:          loop,
		Volume:        volume,
	}
	instance.presentationArtifacts = append(instance.presentationArtifacts, artifact)
	instance.mu.Unlock()
	instance.actionMu.Unlock()

	if err := e.persistGame(gameID); err != nil {
		return presentationArtifactSummary(artifact), &PresentationArtifactPersistError{Sequence: artifact.Sequence, Cause: err}
	}
	return presentationArtifactSummary(artifact), nil
}

func (e *Engine) RecordPresentationEvent(gameID string, stateRevision uint64, kind string) (PresentationArtifactSummary, error) {
	if kind != "stop_audio" {
		return PresentationArtifactSummary{}, fmt.Errorf("unsupported presentation event %q", kind)
	}
	instance, err := e.game(gameID)
	if err != nil {
		return PresentationArtifactSummary{}, err
	}
	instance.actionMu.Lock()
	instance.mu.Lock()
	if stateRevision == 0 || stateRevision != instance.stateRevision {
		currentRevision := instance.stateRevision
		instance.mu.Unlock()
		instance.actionMu.Unlock()
		return PresentationArtifactSummary{}, fmt.Errorf("presentation event is for state revision %d, but the current revision is %d", stateRevision, currentRevision)
	}
	if len(instance.presentationArtifacts) >= MaxPresentationArtifactCount {
		instance.mu.Unlock()
		instance.actionMu.Unlock()
		return PresentationArtifactSummary{}, ErrPresentationArtifactLimit
	}
	var actionNumber uint64
	if len(instance.actions) > 0 {
		actionNumber = instance.actions[len(instance.actions)-1].ActionNumber
	}
	artifact := PresentationArtifact{
		Sequence:      uint64(len(instance.presentationArtifacts) + 1),
		Kind:          kind,
		ActionNumber:  actionNumber,
		StateRevision: stateRevision,
	}
	instance.presentationArtifacts = append(instance.presentationArtifacts, artifact)
	instance.mu.Unlock()
	instance.actionMu.Unlock()
	if err := e.persistGame(gameID); err != nil {
		return presentationArtifactSummary(artifact), &PresentationArtifactPersistError{Sequence: artifact.Sequence, Cause: err}
	}
	return presentationArtifactSummary(artifact), nil
}

func (e *Engine) ListPresentationArtifacts(gameID string) ([]PresentationArtifactSummary, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return nil, err
	}
	instance.actionMu.Lock()
	defer instance.actionMu.Unlock()
	instance.mu.RLock()
	defer instance.mu.RUnlock()
	summaries := make([]PresentationArtifactSummary, len(instance.presentationArtifacts))
	for index, artifact := range instance.presentationArtifacts {
		summaries[index] = presentationArtifactSummary(artifact)
	}
	return summaries, nil
}

func (e *Engine) GetPresentationArtifact(gameID string, sequence uint64) (PresentationArtifact, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return PresentationArtifact{}, err
	}
	instance.actionMu.Lock()
	defer instance.actionMu.Unlock()
	instance.mu.RLock()
	defer instance.mu.RUnlock()
	if sequence == 0 || sequence > uint64(len(instance.presentationArtifacts)) {
		return PresentationArtifact{}, ErrPresentationArtifactNotFound
	}
	artifact := instance.presentationArtifacts[sequence-1]
	artifact.Data = append([]byte(nil), artifact.Data...)
	return artifact, nil
}

func supportedPresentationMIME(mimeType string) bool {
	switch mimeType {
	case "image/png", "image/jpeg", "audio/wav", "audio/ogg", "audio/mpeg":
		return true
	default:
		return false
	}
}

func presentationArtifactSummary(artifact PresentationArtifact) PresentationArtifactSummary {
	return PresentationArtifactSummary{
		Sequence:      artifact.Sequence,
		Kind:          artifact.Kind,
		ActionNumber:  artifact.ActionNumber,
		StateRevision: artifact.StateRevision,
		MIMEType:      artifact.MIMEType,
		Bytes:         len(artifact.Data),
		Loop:          artifact.Loop,
		Volume:        artifact.Volume,
	}
}

func clonePresentationArtifacts(artifacts []PresentationArtifact) []PresentationArtifact {
	cloned := make([]PresentationArtifact, len(artifacts))
	for index, artifact := range artifacts {
		artifact.Data = append([]byte(nil), artifact.Data...)
		cloned[index] = artifact
	}
	return cloned
}

func validatePresentationArtifacts(artifacts []PresentationArtifact, stateRevision uint64, actions []GameAction) error {
	if len(artifacts) > MaxPresentationArtifactCount {
		return errors.New("presentation artifact count exceeds the supported limit")
	}
	var totalBytes int
	for index, artifact := range artifacts {
		if artifact.Sequence != uint64(index+1) {
			return fmt.Errorf("presentation artifact %d has invalid sequence", index+1)
		}
		switch artifact.Kind {
		case "media":
			if !supportedPresentationMIME(artifact.MIMEType) || len(artifact.Data) == 0 || len(artifact.Data) > MaxPresentationArtifactBytes {
				return fmt.Errorf("presentation artifact %d has invalid media type or size", index+1)
			}
		case "stop_audio":
			if artifact.MIMEType != "" || len(artifact.Data) != 0 || artifact.Loop || artifact.Volume != 0 {
				return fmt.Errorf("presentation event %d has unexpected media data", index+1)
			}
		default:
			return fmt.Errorf("presentation artifact %d has unsupported kind", index+1)
		}
		if artifact.StateRevision == 0 || artifact.StateRevision > stateRevision || artifact.Volume < 0 || artifact.Volume > 1 {
			return fmt.Errorf("presentation artifact %d has invalid revision or playback options", index+1)
		}
		if artifact.ActionNumber > uint64(len(actions)) {
			return fmt.Errorf("presentation artifact %d refers to an unknown action", index+1)
		}
		if artifact.ActionNumber > 0 && actions[artifact.ActionNumber-1].StateRevision != artifact.StateRevision {
			return fmt.Errorf("presentation artifact %d does not match its action revision", index+1)
		}
		totalBytes += len(artifact.Data)
		if totalBytes > MaxPresentationBytesTotal {
			return errors.New("presentation artifacts exceed the total save limit")
		}
	}
	return nil
}
