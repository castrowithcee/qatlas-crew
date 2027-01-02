package client

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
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
	heard int  // events so far
	known bool // news holds an answer
	// entries are those over a limit, of the revision entriesOf.
	entries        []api.OverviewLargeEntry
	entriesOf      string
	asking, failed bool
}

// Large is how many files and functions of a repository are over their limits, as last heard of. It is false while
// AskLarge has not answered for it. Everything that shows these numbers takes them from here.
func (c *Client) Large(space state.ID, repo string) (api.OverviewLargeNews, bool) {
	r, ok := c.large[largeKey{space, repo}]
	return r.news, ok && r.known
}

// LargeEntries are the files and functions over their limits, as last asked for. They may be older than the numbers
// of Large until WantLarge has got them again.
func (c *Client) LargeEntries(space state.ID, repo string) []api.OverviewLargeEntry {
	return c.large[largeKey{space, repo}].entries
}

// WantLarge asks for a repository that has not been asked for, and with entries also once more when the entries are
// older than the numbers. It reports whether it has asked, done is then called with the answer. A repository that
// could not be measured is left until RetryLarge.
func (c *Client) WantLarge(space state.ID, repo string, entries bool, done func()) bool {
	r := c.large[largeKey{space, repo}]
	if !c.Can(proto.CapLargeFiles) || r.asking || r.failed || r.known && (!entries || r.entriesOf == r.news.Revision) {
		return false
	}
	c.AskLarge(api.OverviewLargeRead{GitAt: api.GitAt{Space: space, Repo: repo}}, func(api.OverviewLarge, error) {
		if done != nil {
			done()
		}
	})
	return true
}

// RetryLarge lets WantLarge ask again where an answer was an error.
func (c *Client) RetryLarge() {
	for key, r := range c.large {
		r.failed = false
		c.large[key] = r
	}
}

// AskLarge asks for overview.large and remembers the numbers. From then on the server tells when they change.
func (c *Client) AskLarge(p api.OverviewLargeRead, done func(api.OverviewLarge, error)) {
	key := largeKey{p.Space, p.Repo}
	r := c.large[key]
	heard := r.heard
	r.asking = true
	c.noteLarge(key, r)
	c.Call(api.MethodOverviewLarge, p, func(res json.RawMessage, err error) {
		var out api.OverviewLarge
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		r := c.large[key]
		r.asking, r.failed = false, err != nil
		if err == nil {
			// News that came while asking is newer than the answer.
			if r.heard == heard {
				r.news = api.OverviewLargeNews{Repo: p.Repo, Revision: out.Revision, Off: out.Off,
					Files: out.Files, Functions: out.Functions}
				r.known = true
			}
			if p.All == "" {
				r.entries, r.entriesOf = out.Entries, out.Revision
			}
		}
		c.noteLarge(key, r)
		done(out, err)
	})
}

func (c *Client) hearLarge(e api.Event) {
	if e.Large == nil {
		return
	}
	key := largeKey{e.Space, e.Large.Repo}
	r := c.large[key]
	r.news, r.known, r.heard = *e.Large, true, r.heard+1
	c.noteLarge(key, r)
}

func (c *Client) noteLarge(key largeKey, r largeRecord) {
	if c.large == nil {
		c.large = map[largeKey]largeRecord{}
	}
	c.large[key] = r
}

// maxTold bounds the messages that wait to be shown.
const maxTold = 8

func (c *Client) hearTold(e api.Event) {
	if e.Told == nil {
		return
	}
	c.told = append(c.told, e)
	c.told = c.told[max(len(c.told)-maxTold, 0):]
}

// LargeTold returns what the server has told agents by itself since the last call, see api.EventLargeTold. Its
// texts are untrusted.
func (c *Client) LargeTold() []api.Event {
	out := c.told
	c.told = nil
	return out
}
