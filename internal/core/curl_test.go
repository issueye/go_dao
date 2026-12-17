package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLinuxInstanceProvidesCurl(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-curl", "curl-node")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, spec.ID, "command -v curl; test -x /usr/bin/curl && echo executable; curl --version")
	if err != nil {
		t.Fatalf("curl in guest: %v", err)
	}
	if res.ExitCode != 0 || res.Stderr != "" {
		t.Fatalf("curl --version exit=%d stderr=%q stdout=%q", res.ExitCode, res.Stderr, res.Stdout)
	}
	for _, want := range []string{
		"/usr/bin/curl",
		"executable",
		"curl " + CurlVersion + " ",
		"Protocols:",
		"HTTP2",
		"HTTPS",
		"Features:",
		"SSL",
	} {
		if !strings.Contains(res.Stdout, want) {
			t.Errorf("guest curl output does not contain %q:\n%s", want, res.Stdout)
		}
	}
}

func TestCurlProvisionKeepsAnImagesOwnCurl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m := testManager(t)
	image := buildTestImage(t, m, "FROM vessel-base\nRUN printf '#!/bin/sh\\necho image-own-curl\\n' > /usr/bin/curl && chmod +x /usr/bin/curl\n")
	spec := testSpec("m-curl-own", "curl-own")
	spec.ImageFile = image
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, spec.ID, "curl --version")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != "image-own-curl" {
		t.Fatalf("Vessel replaced the image's own curl: exit=%d stdout=%q stderr=%q", res.ExitCode, res.Stdout, res.Stderr)
	}
}
