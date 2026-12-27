package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.2.0", 0},
		{"v0.2.1", "0.2.0", 1},
		{"0.2.0", "0.3.0", -1},
		{"1.0.0", "0.9.9", 1},
		{"0.2.0-beta.1", "0.2.0", -1},
		{"0.2.0", "0.2.0-beta.1", 1},
		{"0.2", "0.2.0", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q,%q)=%d want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if !UpdateAvailable("0.2.0", "0.2.1") || UpdateAvailable("0.2.0", "0.2.0") {
		t.Error("UpdateAvailable mismatch")
	}
}

func TestCheckLatestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://example.com/r"}`))
	}))
	defer srv.Close()
	old := UpdateCheckURL
	UpdateCheckURL = srv.URL
	defer func() { UpdateCheckURL = old }()
	info, err := CheckLatestRelease(context.Background())
	if err != nil || info.Version != "0.3.0" || info.URL != "https://example.com/r" {
		t.Fatalf("info=%+v err=%v", info, err)
	}
}
