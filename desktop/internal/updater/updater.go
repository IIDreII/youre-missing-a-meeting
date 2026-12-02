// Package updater checks the GitHub releases API for newer versions of ymm.
package updater

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// releasesAPI is the GitHub releases endpoint. Tests override this to use a local server.
var releasesAPI = "https://api.github.com/repos/dirtybirthdaycake/youre-missing-a-meeting/releases/latest"

// LatestTag fetches the latest release tag (e.g. "v1.2.3") from GitHub.
// Returns an empty string on any error so callers can treat it as "no update".
func LatestTag() (string, error) {
	return latestTagFromURL(releasesAPI)
}

func latestTagFromURL(api_url string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, api_url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ymm-updater")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github API: HTTP %d", resp.StatusCode)
	}

	var body struct {
		TagName string `json:"tag_name"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	return body.TagName, nil
}

// IsNewer reports whether latest is a later release version than current.
// current is the value of the version ldflags variable (e.g. "1.2.3" or "dev").
func IsNewer(latest, current string) bool {
	if latest == "" || current == "dev" || current == "" {
		return false
	}
	latest_parts, ok_latest := parse_version(latest)
	current_parts, ok_current := parse_version(current)
	if !ok_latest || !ok_current {
		// Not comparable (e.g. a snapshot build): don't nag.
		return false
	}
	for i := range latest_parts {
		if latest_parts[i] != current_parts[i] {
			return latest_parts[i] > current_parts[i]
		}
	}
	return false
}

// parse_version extracts major.minor.patch from strings like "v1.2.3" or
// "1.2.3-rc1". Pre-release and build suffixes are ignored.
func parse_version(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
