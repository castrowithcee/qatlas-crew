package client

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// largeKey names a repository as the requests of overview.large do: the space or tab whose folder counts, and the
// repository as git.repos names it.
type largeKey struct {
	space state.ID
	repo  string
}

type largeRecord struct {
	news  api.OverviewLargeNews
	heard int // events so far
}

// Large is how many files and functions of a repository are over their limits, as last heard of. It is false while
// AskLarge has not answered for it. Everything that shows these numbers takes them from here.
func (c *Client) Large(space state.ID, repo string) (api.OverviewLargeNews, bool) {
	r, ok := c.large[largeKey{space, repo}]
	return r.news, ok
}

// AskLarge asks for overview.large and remembers the numbers. From then on the server tells when they change.
func (c *Client) AskLarge(p api.OverviewLargeRead, done func(api.OverviewLarge, error)) {
	key := largeKey{p.Space, p.Repo}
	heard := c.large[key].heard
	c.Call(api.MethodOverviewLarge, p, func(res json.RawMessage, err error) {
		var out api.OverviewLarge
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		// News that came while asking is newer than the answer.
		if err == nil && c.large[key].heard == heard {
			c.noteLarge(key, largeRecord{heard: heard, news: api.OverviewLargeNews{Repo: p.Repo, Revision: out.Revision,
				Off: out.Off, Files: out.Files, Functions: out.Functions}})
		}
		done(out, err)
	})
}

func (c *Client) hearLarge(e api.Event) {
	if e.Large == nil {
		return
	}
	key := largeKey{e.Space, e.Large.Repo}
	c.noteLarge(key, largeRecord{news: *e.Large, heard: c.large[key].heard + 1})
}

func (c *Client) noteLarge(key largeKey, r largeRecord) {
	if c.large == nil {
		c.large = map[largeKey]largeRecord{}
	}
	c.large[key] = r
}
