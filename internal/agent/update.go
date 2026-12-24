package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	fetchTimeout = 30 * time.Second
	maxRedirects = 5
	// userAgent says nothing about the user or the machine.
	userAgent = "qcrew"
)

// Update fetches the index in the folder at base and takes over every rule file
// that is newer than the one in use. A file that cannot be used changes nothing
// and does not stop the others. Only https is followed. Calls must not overlap.
func (c *Catalog) Update(ctx context.Context, client *http.Client, base string) error {
	c.adopt() // another session may have fetched meanwhile
	cl := *client
	cl.CheckRedirect = httpsOnly
	if cl.Timeout == 0 {
		cl.Timeout = fetchTimeout
	}
	data, err := fetch(ctx, &cl, base, IndexFile)
	if err != nil {
		return err
	}
	var x index
	if err := json.Unmarshal(data, &x); err != nil {
		return fmt.Errorf("index: %w", err)
	}
	if x.Format != indexFormat {
		return fmt.Errorf("index has format %d, this version reads %d", x.Format, indexFormat)
	}
	var errs []error
	for _, r := range x.Rules {
		errs = append(errs, c.updateRule(ctx, &cl, base, r))
	}
	return errors.Join(errs...)
}

func httpsOnly(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) > maxRedirects {
		return errors.New("redirect refused")
	}
	return nil
}

// updateRule handles one entry of the index, which is not trusted: the file
// name is made from a known agent, never taken from the index.
func (c *Catalog) updateRule(ctx context.Context, client *http.Client, base string, r indexRule) error {
	e, known := c.agents[r.Agent]
	if !known || ctx.Err() != nil || checkVersion(r.Version) != nil || compareVersions(r.Version, e.version()) <= 0 {
		return nil
	}
	id := e.bundled.ID
	data, err := fetch(ctx, client, base, id+".toml")
	if err != nil {
		return err
	}
	if !strings.EqualFold(checksum(data), r.SHA256) {
		return fmt.Errorf("%s: checksum does not match the index", id)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l, err := c.check(id, string(data))
	if err != nil {
		return err
	}
	if compareVersions(*l.Manifest.Version, r.Version) != 0 {
		return fmt.Errorf("%s: version does not match the index", id)
	}
	err = c.keep(id, string(data)) // used for now even if it cannot be kept
	c.install(id, l)
	return err
}

// fetch reads the file name in the folder at base, at most maxFileBytes.
func fetch(ctx context.Context, client *http.Client, base, name string) ([]byte, error) {
	addr, err := url.JoinPath(base, name)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "https" {
		return nil, errors.New("only https addresses are fetched")
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", name, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxFileBytes+1))
	if err == nil && len(data) > maxFileBytes {
		err = fmt.Errorf("%s: file too large", name)
	}
	return data, err
}
