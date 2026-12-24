package release

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	// newsAsset is the file of a release that says what is new, under the name the release workflow gives it.
	newsAsset = "news.md"
	// newsTimeout is short, because the user waits for it and the update works without.
	newsTimeout = 10 * time.Second
	// newsLimit keeps the newest releases of a file, which come first.
	newsLimit = 64 << 10
)

// News loads the news file of the release called version. It is foreign text: nothing signs it, so who shows it
// cleans it.
func (u *Updater) News(ctx context.Context, version string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, newsTimeout)
	defer cancel()
	api := u.client.RepositoryAPI
	b, err := u.get(ctx, api+"/releases/tags/"+url.PathEscape(version), "application/vnd.github+json", 1<<20)
	if err != nil {
		return "", clean("load the news", err)
	}
	var found struct {
		Assets []struct{ Name, URL string }
	}
	if err := json.Unmarshal(b, &found); err != nil {
		return "", clean("load the news", err)
	}
	for _, a := range found.Assets {
		// Only the repository itself is asked.
		if a.Name != newsAsset || !strings.HasPrefix(a.URL, api+"/releases/assets/") ||
			slices.Contains(strings.Split(a.URL, "/"), "..") {
			continue
		}
		if b, err = u.get(ctx, a.URL, "application/octet-stream", newsLimit); err != nil {
			return "", clean("load the news", err)
		}
		return strings.ToValidUTF8(string(b), ""), nil
	}
	return "", fmt.Errorf("version %q has no news", version)
}

// get returns at most limit bytes of what is at address.
func (u *Updater) get(ctx context.Context, address, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", u.client.UserAgent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the release server answered %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}
