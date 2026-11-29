package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PierreOliveira1/pandora/internal/upgrade"
)

const (
	checkInterval = 24 * time.Hour
	checkTimeout  = 10 * time.Second
)

type Checker struct {
	Path    string
	Current string
	Latest  func(ctx context.Context) (string, error)
	Now     func() time.Time
}

type state struct {
	CheckedAt  time.Time `json:"checked_at"`
	Latest     string    `json:"latest"`
	RemindedAt time.Time `json:"reminded_at"`
}

func Enabled(getenv func(string) string, current string) bool {
	if getenv != nil && getenv("PANDORA_NO_UPDATE_CHECK") != "" {
		return false
	}
	return current != "dev" && !strings.Contains(current, "+")
}

func (c Checker) Refresh(ctx context.Context) error {
	now := c.now()
	current := c.load()
	if !current.CheckedAt.IsZero() && now.Sub(current.CheckedAt) < checkInterval {
		return nil
	}

	latestCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	var latestErr error
	if c.Latest == nil {
		latestErr = errors.New("update checker has no latest version function")
	} else if latest, err := c.Latest(latestCtx); err != nil {
		latestErr = err
	} else {
		current.Latest = latest
	}
	current.CheckedAt = now
	saveErr := c.save(current)
	if latestErr != nil {
		return errors.Join(latestErr, saveErr)
	}
	return saveErr
}

func (c Checker) Available() (string, bool) {
	current := c.load()
	if current.Latest == "" || !upgrade.Newer(current.Latest, c.Current) {
		return "", false
	}
	return current.Latest, true
}

func (c Checker) Remind() (string, bool) {
	current := c.load()
	if current.Latest == "" || !upgrade.Newer(current.Latest, c.Current) {
		return "", false
	}
	now := c.now()
	if !current.RemindedAt.IsZero() && now.Sub(current.RemindedAt) < checkInterval {
		return "", false
	}
	current.RemindedAt = now
	_ = c.save(current)
	return current.Latest, true
}

func (c Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c Checker) load() state {
	data, err := os.ReadFile(c.Path)
	if err != nil {
		return state{}
	}
	var current state
	if err := json.Unmarshal(data, &current); err != nil {
		return state{}
	}
	return current
}

func (c Checker) save(current state) error {
	if c.Path == "" {
		return errors.New("update state path is empty")
	}
	dir := filepath.Dir(c.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating update cache directory: %w", err)
	}
	data, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("encoding update state: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".update-*.json")
	if err != nil {
		return fmt.Errorf("creating update state file: %w", err)
	}
	name := temp.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(name)
		}
	}()
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return fmt.Errorf("setting update state permissions: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("writing update state: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("closing update state: %w", err)
	}
	if err := os.Rename(name, c.Path); err != nil {
		return fmt.Errorf("replacing update state: %w", err)
	}
	remove = false
	return nil
}
