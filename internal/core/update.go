package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// UpdateCheckURL is the GitHub API endpoint for the latest formal release.
// Tests point it at a local server.
var UpdateCheckURL = "https://api.github.com/repos/issueye/go_dao/releases/latest"

// ReleaseInfo is the subset of a GitHub release the update check needs.
type ReleaseInfo struct {
	Version string // without the leading v
	URL     string
}

// CheckLatestRelease fetches the latest formal release. It never downloads
// or executes anything; the caller only notifies the user.
func CheckLatestRelease(ctx context.Context) (ReleaseInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, UpdateCheckURL, nil)
	if err != nil {
		return ReleaseInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Vessel/"+AppVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ReleaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("更新检查失败：HTTP %d", resp.StatusCode)
	}
	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ReleaseInfo{}, err
	}
	version := strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v")
	if version == "" {
		return ReleaseInfo{}, fmt.Errorf("更新检查失败：响应缺少版本号")
	}
	return ReleaseInfo{Version: version, URL: payload.HTMLURL}, nil
}

// CompareVersions compares dotted numeric versions ("0.2.0", optional
// leading v, prerelease suffix ignored for ordering against the release).
// Returns -1, 0 or 1. Unparseable parts count as 0.
func CompareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	// A prerelease of the same version is older than the release itself.
	preA, preB := strings.Contains(a, "-"), strings.Contains(b, "-")
	switch {
	case preA && !preB:
		return -1
	case !preA && preB:
		return 1
	}
	return 0
}

func versionParts(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	var out [3]int
	for i, part := range strings.Split(v, ".") {
		if i >= 3 {
			break
		}
		out[i], _ = strconv.Atoi(part)
	}
	return out
}

// UpdateAvailable reports whether latest is newer than current.
func UpdateAvailable(current, latest string) bool {
	return CompareVersions(latest, current) > 0
}
