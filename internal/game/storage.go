package game

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// EnablePersistence restores locally saved games and enables automatic snapshots.
func (e *Engine) EnablePersistence(root string) error {
	if strings.TrimSpace(root) == "" {
		return errors.New("game save directory is empty")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create game save directory: %w", err)
	}

	e.mu.Lock()
	if len(e.games) != 0 {
		e.mu.Unlock()
		return errors.New("game persistence must be enabled before starting games")
	}
	e.persistenceDir = root
	e.mu.Unlock()

	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("read game save directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		data, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			return fmt.Errorf("read game save %q: %w", entry.Name(), err)
		}
		if _, err := e.importSave(data, id, false); err != nil {
			return fmt.Errorf("restore game save %q: %w", entry.Name(), err)
		}
		if info, err := entry.Info(); err == nil {
			e.backfillGameTimes(id, info.ModTime())
		}
		migrated, err := e.ExportSave(id)
		if err != nil {
			return fmt.Errorf("convert game save %q: %w", entry.Name(), err)
		}
		if !bytes.Equal(data, migrated) {
			if err := e.writeGameSave(id); err != nil {
				return fmt.Errorf("persist converted game save %q: %w", entry.Name(), err)
			}
		}
	}
	return nil
}

// DeleteGame removes a local game and its persisted save without affecting exported copies.
func (e *Engine) DeleteGame(gameID string) error {
	instance, err := e.game(gameID)
	if err != nil {
		return err
	}
	instance.persistMu.Lock()
	defer instance.persistMu.Unlock()
	instance.actionMu.Lock()
	defer instance.actionMu.Unlock()

	e.mu.Lock()
	if e.games[gameID] != instance {
		e.mu.Unlock()
		return ErrGameNotFound
	}
	root := e.persistenceDir
	e.mu.Unlock()
	if root != "" {
		path := filepath.Join(root, gameID+".json")
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("delete game save: %w", err)
		}
	}

	e.mu.Lock()
	delete(e.games, gameID)
	e.mu.Unlock()
	return nil
}

// backfillGameTimes gives saves written before session timestamps existed the file's modification time.
func (e *Engine) backfillGameTimes(gameID string, modified time.Time) {
	instance, err := e.game(gameID)
	if err != nil {
		return
	}
	modified = modified.UTC().Truncate(time.Second)
	instance.mu.Lock()
	if instance.updatedAt.IsZero() {
		instance.updatedAt = modified
	}
	if instance.createdAt.IsZero() {
		instance.createdAt = instance.updatedAt
	}
	instance.mu.Unlock()
}

// persistGame records a state change: it stamps the session as just played, then writes the save.
func (e *Engine) persistGame(gameID string) error {
	if instance, err := e.game(gameID); err == nil {
		instance.mu.Lock()
		instance.updatedAt = time.Now().UTC().Truncate(time.Second)
		if instance.createdAt.IsZero() {
			instance.createdAt = instance.updatedAt
		}
		instance.mu.Unlock()
	}
	return e.writeGameSave(gameID)
}

func (e *Engine) writeGameSave(gameID string) error {
	e.mu.RLock()
	root := e.persistenceDir
	e.mu.RUnlock()
	if root == "" {
		return nil
	}
	instance, err := e.game(gameID)
	if err != nil {
		return err
	}
	instance.persistMu.Lock()
	defer instance.persistMu.Unlock()

	data, err := e.ExportSave(gameID)
	if err != nil {
		return fmt.Errorf("snapshot game %q: %w", gameID, err)
	}
	temporary, err := os.CreateTemp(root, ".game-save-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary game save: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return fmt.Errorf("secure temporary game save: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return fmt.Errorf("write temporary game save: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return fmt.Errorf("sync temporary game save: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary game save: %w", err)
	}
	if err := os.Rename(temporaryPath, filepath.Join(root, gameID+".json")); err != nil {
		return fmt.Errorf("replace game save: %w", err)
	}
	return nil
}
