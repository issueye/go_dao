package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"sync"
)

// ServeStdio serves newline-delimited JSON-RPC over r/w, the MCP stdio
// transport. Requests run concurrently; replies are serialized.
// Notifications (no reply) are handled inline so cancellation takes
// effect while its call is still running. Returns when r reaches EOF.
func (s *Server) ServeStdio(ctx context.Context, r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), MaxBodyBytes)
	var writeMu sync.Mutex
	var wg sync.WaitGroup
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		if len(line) == 0 {
			continue
		}
		if isNotification(line) {
			s.Handle(ctx, line)
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			reply := s.Handle(ctx, line)
			if len(reply.Body) == 0 {
				return
			}
			writeMu.Lock()
			defer writeMu.Unlock()
			_, _ = w.Write(append(reply.Body, '\n'))
		}()
	}
	wg.Wait()
	return scanner.Err()
}

func isNotification(line []byte) bool {
	// A JSON-RPC notification has a method but no id. Batch arrays are
	// treated as requests.
	var probe struct {
		Method string `json:"method"`
		ID     any    `json:"id"`
	}
	if err := json.Unmarshal(line, &probe); err != nil {
		return false
	}
	return probe.Method != "" && probe.ID == nil
}
