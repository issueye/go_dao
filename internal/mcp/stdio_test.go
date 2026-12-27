package mcp

import (
	"context"
	"strings"
	"testing"
)

func TestServeStdioRoundTrip(t *testing.T) {
	s := testServer()
	in := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"message":"stdio"}}}`,
		"",
	}, "\n"))
	var out strings.Builder
	if err := s.ServeStdio(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("replies = %d: %s", len(lines), out.String())
	}
	if !strings.Contains(out.String(), "stdio") {
		t.Fatalf("echo reply missing: %s", out.String())
	}
}
