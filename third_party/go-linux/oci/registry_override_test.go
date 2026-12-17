package oci

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeRegistry(t *testing.T) {
	good := map[string]string{
		"mirror.example.com":                "https://mirror.example.com",
		" mirror.example.com:5443/ ":        "https://mirror.example.com:5443",
		"https://mirror.example.com/hub/":   "https://mirror.example.com/hub",
		"http://127.0.0.1:5000":             "http://127.0.0.1:5000",
		"localhost:5000":                    "http://localhost:5000",
		"https://user.example.com/a/b/../c": "https://user.example.com/a/c",
	}
	for in, want := range good {
		got, err := NormalizeRegistry(in)
		if err != nil || got != want {
			t.Errorf("NormalizeRegistry(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://mirror.example.com", "https://", "https://host?x", "https://user:pass@host"} {
		if got, err := NormalizeRegistry(bad); err == nil {
			t.Errorf("NormalizeRegistry(%q) = %q, want an error", bad, got)
		}
	}
}

func TestPullUsesConfiguredDockerHubRegistry(t *testing.T) {
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.Path)
		http.NotFound(w, r)
	}))
	defer server.Close()

	_, err := Pull(context.Background(), "alpine:3.22", Options{CacheDir: t.TempDir(), Registry: server.URL + "/mirror/"})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("Pull with registry override error = %v, want the test registry's 404", err)
	}
	if len(requested) != 1 || requested[0] != "/mirror/v2/library/alpine/manifests/3.22" {
		t.Fatalf("registry requests = %v", requested)
	}
}
