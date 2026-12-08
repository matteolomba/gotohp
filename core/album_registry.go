package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// AlbumRegistry remembers album keys created by gotohp so a later run can add
// to the same album instead of creating a second one with the same name.
type AlbumRegistryEntry struct {
	AlbumKey string `json:"album_key"`
}

type AlbumRegistryData map[string]map[string]AlbumRegistryEntry

type AlbumRegistry struct {
	mu      sync.Mutex
	path    string
	entries AlbumRegistryData
	loaded  bool
}

func NewAlbumRegistry(path string) *AlbumRegistry {
	return &AlbumRegistry{path: path}
}

func normalizeAlbumAccount(account string) string {
	return strings.ToLower(strings.TrimSpace(account))
}

func normalizeAlbumName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

func albumRegistryPath() string {
	if ConfigPath != "" {
		return filepath.Join(filepath.Dir(ConfigPath), "albums.json")
	}
	directory, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(directory, "gotohp", "albums.json")
}

func selectedAccountEmail() string {
	configMu.RLock()
	defer configMu.RUnlock()
	return AppConfig.Account.Selected
}

func (r *AlbumRegistry) Get(account, name string) (string, bool) {
	if r == nil {
		return "", false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.loadLocked(); err != nil {
		return "", false
	}
	accountEntries := r.entries[normalizeAlbumAccount(account)]
	entry, ok := accountEntries[normalizeAlbumName(name)]
	if !ok || entry.AlbumKey == "" {
		return "", false
	}
	return entry.AlbumKey, true
}

func (r *AlbumRegistry) Set(account, name, albumKey string) error {
	if r == nil {
		return nil
	}
	if strings.TrimSpace(albumKey) == "" {
		return fmt.Errorf("album key cannot be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.loadLocked(); err != nil {
		return err
	}
	accountKey := normalizeAlbumAccount(account)
	nameKey := normalizeAlbumName(name)
	if r.entries[accountKey] == nil {
		r.entries[accountKey] = make(map[string]AlbumRegistryEntry)
	}
	r.entries[accountKey][nameKey] = AlbumRegistryEntry{AlbumKey: strings.TrimSpace(albumKey)}
	return r.saveLocked()
}

func (r *AlbumRegistry) Delete(account, name string) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.loadLocked(); err != nil {
		return err
	}
	accountKey := normalizeAlbumAccount(account)
	delete(r.entries[accountKey], normalizeAlbumName(name))
	if len(r.entries[accountKey]) == 0 {
		delete(r.entries, accountKey)
	}
	return r.saveLocked()
}

func (r *AlbumRegistry) loadLocked() error {
	if r.loaded {
		return nil
	}
	r.loaded = true
	r.entries = make(AlbumRegistryData)
	if r.path == "" {
		return fmt.Errorf("album registry path is empty")
	}
	info, err := os.Lstat(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect album registry: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("album registry is not a regular file")
	}
	if info.Size() > 10<<20 {
		return fmt.Errorf("album registry exceeds 10 MB")
	}
	data, err := os.ReadFile(r.path)
	if err != nil {
		return fmt.Errorf("read album registry: %w", err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, &r.entries); err != nil {
		return fmt.Errorf("parse album registry: %w", err)
	}
	if r.entries == nil {
		r.entries = make(AlbumRegistryData)
	}
	return nil
}

func (r *AlbumRegistry) saveLocked() error {
	directory := filepath.Dir(r.path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create album registry directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".albums-*.json")
	if err != nil {
		return fmt.Errorf("create album registry temporary file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("protect album registry: %w", err)
	}
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(r.entries); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("encode album registry: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync album registry: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close album registry: %w", err)
	}
	if err := os.Rename(temporaryPath, r.path); err != nil {
		return fmt.Errorf("replace album registry: %w", err)
	}
	return nil
}
