// Command checknode compares the checksums and sizes of the Node.js that Crew downloads with the release. It
// needs the network.
//
// Exit codes: 0 equal, 1 differences, 2 the release could not be loaded.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/extprogram"

	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
)

// maxSums bounds the list of checksums of a release.
const maxSums = 1 << 20

var errLoad = errors.New("could not load the release, nothing is known about differences")

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	diffs, err := check(ctx, http.DefaultClient, sentinel.NodeRelease.Program)
	for _, d := range diffs {
		fmt.Println(d)
	}
	switch {
	case err != nil:
		fmt.Fprintln(os.Stderr, "checknode:", err)
		os.Exit(2)
	case len(diffs) > 0:
		fmt.Fprintf(os.Stderr, "checknode: %d differences from the release\n", len(diffs))
		os.Exit(1)
	}
	fmt.Println("the Node.js to download matches the release")
}

// check returns where p differs from the release next to its archives.
func check(ctx context.Context, client *http.Client, p extprogram.Program) ([]string, error) {
	var diffs []string
	sums := map[string]map[string]string{} // by address of the list
	for _, s := range p.Sources {
		dir, name := path.Split(s.URL)
		list := dir + "SHASUMS256.txt"
		if sums[list] == nil {
			got, err := checksums(ctx, client, list)
			if err != nil {
				return diffs, fmt.Errorf("%w: %w", errLoad, err)
			}
			sums[list] = got
		}
		if got := sums[list][name]; !strings.EqualFold(got, s.SHA256) {
			diffs = append(diffs, fmt.Sprintf("%s: checksum %s is recorded, the release names %q", name, s.SHA256, got))
		}
		res, err := get(ctx, client, http.MethodHead, s.URL)
		if err != nil {
			return diffs, fmt.Errorf("%w: %w", errLoad, err)
		}
		_ = res.Body.Close()
		if res.ContentLength != s.MaxBytes {
			diffs = append(diffs, fmt.Sprintf("%s: size %d is recorded, the release has %d", name, s.MaxBytes,
				res.ContentLength))
		}
	}
	slices.Sort(diffs)
	return diffs, nil
}

func get(ctx context.Context, client *http.Client, method, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return res, nil
}

// checksums reads a list of "checksum  name" lines.
func checksums(ctx context.Context, client *http.Client, url string) (map[string]string, error) {
	res, err := get(ctx, client, http.MethodGet, url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out := map[string]string{}
	lines := bufio.NewScanner(io.LimitReader(res.Body, maxSums))
	for lines.Scan() {
		if f := strings.Fields(lines.Text()); len(f) == 2 {
			out[f[1]] = f[0]
		}
	}
	return out, lines.Err()
}
