package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRegistrySettingNormalizesValidatesAndPersists(t *testing.T) {
	m := testManager(t)
	if got := m.ociOptions().Registry; got != "" {
		t.Fatalf("default pull registry = %q, want official default", got)
	}
	if err := m.SetRegistry(" mirror.example.com/hub/ "); err != nil {
		t.Fatal(err)
	}
	if got := m.Registry(); got != "https://mirror.example.com/hub" {
		t.Fatalf("normalized registry = %q", got)
	}
	if got := m.ociOptions().Registry; got != "https://mirror.example.com/hub" {
		t.Fatalf("oci.Pull options registry = %q", got)
	}
	if err := m.SetRegistry("ftp://not-http.example"); err == nil {
		t.Fatal("invalid registry scheme was accepted")
	}
	if got := m.Registry(); got != "https://mirror.example.com/hub" {
		t.Fatalf("invalid update changed registry to %q", got)
	}
	if err := m.SetRegistry(""); err != nil || m.Registry() != "" {
		t.Fatalf("reset registry = %q, %v", m.Registry(), err)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	store := NewStore(path)
	st := DefaultState()
	st.Registry = "https://mirror.example.com"
	if err := store.Save(st); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Registry != "https://mirror.example.com" {
		t.Fatalf("persisted registry = %q", loaded.Registry)
	}
}

func TestPullImageContactsConfiguredRegistry(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		http.NotFound(w, r)
	}))
	defer server.Close()

	m := testManager(t)
	if err := m.SetRegistry(server.URL + "/hub/"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := m.PullImage(ctx, "alpine:3.22")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("PullImage via mirror error = %v, want mirror's 404", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(paths) != 1 || paths[0] != "/hub/v2/library/alpine/manifests/3.22" {
		t.Fatalf("mirror requests = %v", paths)
	}
}
