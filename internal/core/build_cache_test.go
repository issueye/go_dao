package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVesselfileBuildCache(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	contextDir := t.TempDir()
	src := filepath.Join(contextDir, "hello.txt")
	if err := os.WriteFile(src, []byte("cache-v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := "FROM vessel-base\nCOPY hello.txt /hello.txt\nRUN cat /hello.txt > /copied.txt\nCMD [\"cat\", \"/copied.txt\"]\n"
	build := func(name string, noCache bool) VesselfileBuildResult {
		t.Helper()
		res, err := m.BuildVesselfile(ctx, text, VesselfileBuildOptions{
			ContextDir: contextDir,
			ImageFile:  filepath.Join(t.TempDir(), name+".img"),
			NoCache:    noCache,
		})
		if err != nil {
			t.Fatalf("build %s: %v\n%s", name, err, res.Log)
		}
		return res
	}

	first := build("first", false)
	if first.Cached {
		t.Fatal("first build must not be cached")
	}
	second := build("second", false)
	if !second.Cached {
		t.Fatalf("second identical build should hit cache:\n%s", second.Log)
	}
	if second.ImageDigest != first.ImageDigest || second.ImageSize != first.ImageSize {
		t.Fatalf("cached image differs: %+v vs %+v", second, first)
	}
	if !strings.Contains(second.Log, "构建缓存命中") {
		t.Fatalf("cache hit not logged:\n%s", second.Log)
	}

	// Changing a COPY source invalidates the cache.
	if err := os.WriteFile(src, []byte("cache-v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	third := build("third", false)
	if third.Cached {
		t.Fatal("changed COPY source must miss the cache")
	}
	// NoCache bypasses even a valid entry.
	fourth := build("fourth", true)
	if fourth.Cached {
		t.Fatal("NoCache build must not be cached")
	}
	// And the v2 entry now hits.
	fifth := build("fifth", false)
	if !fifth.Cached {
		t.Fatalf("v2 rebuild should hit cache:\n%s", fifth.Log)
	}
}
