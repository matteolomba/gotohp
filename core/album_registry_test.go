package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAlbumRegistryPersistsAndReusesKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "albums.json")
	registry := NewAlbumRegistry(path)
	if err := registry.Set("User@Example.com", "Trip", "AF1Qip-trip"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	reloaded := NewAlbumRegistry(path)
	key, ok := reloaded.Get("user@example.com", " trip ")
	if !ok || key != "AF1Qip-trip" {
		t.Fatalf("Get = %q, %v; want AF1Qip-trip, true", key, ok)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("registry permissions = %o, want 600", got)
	}
}

func TestAlbumRegistrySeparatesAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "albums.json")
	registry := NewAlbumRegistry(path)
	if err := registry.Set("first@example.com", "Trip", "AF1Qip-first"); err != nil {
		t.Fatal(err)
	}
	if err := registry.Set("second@example.com", "Trip", "AF1Qip-second"); err != nil {
		t.Fatal(err)
	}

	if key, _ := registry.Get("first@example.com", "Trip"); key != "AF1Qip-first" {
		t.Fatalf("first account key = %q", key)
	}
	if key, _ := registry.Get("second@example.com", "Trip"); key != "AF1Qip-second" {
		t.Fatalf("second account key = %q", key)
	}
}

func TestAlbumRegistryDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "albums.json")
	registry := NewAlbumRegistry(path)
	if err := registry.Set("user@example.com", "Trip", "AF1Qip-trip"); err != nil {
		t.Fatal(err)
	}
	if err := registry.Delete("user@example.com", "Trip"); err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Get("user@example.com", "Trip"); ok {
		t.Fatal("entry still present after Delete")
	}
}

func TestAlbumRegistryRejectsSymlink(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "target.json")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "albums.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	registry := NewAlbumRegistry(link)
	if err := registry.Set("user@example.com", "Trip", "AF1Qip-trip"); err == nil {
		t.Fatal("expected symlink registry to be rejected")
	}
}

func TestAlbumRegistryCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "albums.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	registry := NewAlbumRegistry(path)
	if _, ok := registry.Get("user@example.com", "Trip"); ok {
		t.Fatal("corrupt registry returned an entry")
	}
	if err := registry.Set("user@example.com", "Trip", "AF1Qip-trip"); err != nil {
		t.Fatalf("expected corrupt registry to be replaced: %v", err)
	}
	if key, ok := registry.Get("user@example.com", "Trip"); !ok || key != "AF1Qip-trip" {
		t.Fatalf("recovered registry Get = %q, %v", key, ok)
	}
}
