package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestServiceEndpoints(t *testing.T) {
	svc := &service{started: time.Now(), hostname: "test-host"}
	handler := svc.handler()

	cases := []struct {
		path, wantType, wantBody string
		status                   int
	}{
		{"/", "text/plain", "hello from vessel-http-server\nhostname: test-host\n", http.StatusOK},
		{"/healthz", "text/plain", "ok\n", http.StatusOK},
		{"/api/echo?message=from-vesselfile", "text/plain", "echo: from-vesselfile\n", http.StatusOK},
		{"/missing", "text/plain", "404 page not found\n", http.StatusNotFound},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status || rec.Body.String() != tc.wantBody || !strings.Contains(rec.Header().Get("Content-Type"), tc.wantType) {
			t.Errorf("GET %s = %d %q (%s), want %d %q (%s)", tc.path, rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"), tc.status, tc.wantBody, tc.wantType)
		}
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/info", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/info = %d", rec.Code)
	}
	var info map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decode /api/info: %v", err)
	}
	if info["hostname"] != "test-host" || info["requests"].(float64) < 5 {
		t.Fatalf("/api/info = %v", info)
	}
}
