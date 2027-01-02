package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"
	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/overview"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	// largeEvery is the pause between two looks at the repositories that clients have asked about.
	largeEvery = 10 * time.Second
	// largeRest is how many times as long as the last look the pause is at least, so that many repositories or a large
	// folder without git keep the server busy for a tenth of the time at most.
	largeRest = 9
	// maxLargeWatches bounds the repositories that are looked at for one client.
	maxLargeWatches = 1000
)

// largeHost lets a test see which files are read.
var largeHost = func(h git.Host) git.Host { return h }

func init() { methods[api.MethodOverviewLarge] = handle((*client).overviewLarge) }

type largeKey struct {
	space string
	repo  string
}

// largeWatch is a repository that a client has asked about, and what it was told last.
type largeWatch struct {
	event         api.Event // names the space and the repository
	root, project string
	key, revision string
}

// largeState is what the answer for a repository depends on.
type largeState struct {
	limits codelimits.Limits
	stamp  string // empty where only measuring tells
	key    string // equal keys give equal answers, empty with an empty stamp
}

func (c *client) overviewLarge(p api.OverviewLargeRead) (any, error) {
	if p.All != "" && p.All != api.LargeAllFiles && p.All != api.LargeAllFunctions {
		return nil, invalid("all is neither files nor functions")
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-c.s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		root, err := c.largeRoot(ctx, p.GitAt)
		if err != nil {
			return nil, err
		}
		project, err := codelimits.ProjectRoot(ctx, githost.Background, githost.Path(root))
		if err != nil {
			return nil, gitError(err)
		}
		state, err := c.s.largeLook(ctx, root, project)
		if err != nil {
			return nil, err
		}
		out, err := c.s.largeAnswer(ctx, root, state, p.All)
		if err != nil {
			return nil, gitError(err)
		}
		c.watchLargeOf(p, largeWatch{root: root, project: project, key: state.key, revision: out.Revision})
		return out, nil
	})
}

// largeRoot is the repository at names, or the folder of the space where it has neither git nor repositories. The home
// directory and the root of a disk are not measured as a folder.
func (c *client) largeRoot(ctx context.Context, at api.GitAt) (string, error) {
	root, err := c.repository(at)
	if err == nil || at.Repo != "" {
		return root, err
	}
	dir, dirErr := c.fileRoot(api.FilesAt{Space: at.Space})
	if dirErr != nil {
		return "", dirErr
	}
	home, _ := os.UserHomeDir()
	if !validDir(dir) || filepath.Dir(dir) == filepath.Clean(dir) || filepath.Clean(dir) == filepath.Clean(home) {
		return "", err
	}
	if repos, reposErr := githost.Repos(ctx, dir); reposErr != nil || len(repos) > 0 {
		return "", err
	}
	return dir, nil
}

func (c *client) watchLargeOf(p api.OverviewLargeRead, w largeWatch) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if !c.attached || !c.conn.Agreed().Has(proto.CapLargeFiles) {
		return
	}
	key := largeKey{string(p.Space), p.Repo}
	if _, known := c.large[key]; !known && len(c.large) >= maxLargeWatches {
		return
	}
	if c.large == nil {
		c.large = map[largeKey]largeWatch{}
	}
	w.event = api.Event{Space: p.Space, Large: &api.OverviewLargeNews{Repo: p.Repo}}
	c.large[key] = w
}

// takeLargeNews is called with s.mu held.
func (c *client) takeLargeNews() (out []*proto.Message) {
	for _, e := range c.largeNews {
		out = append(out, &proto.Message{
			Kind: proto.KindEvent, Seq: max(c.seq, 1), Method: api.EventLargeFiles, Params: encode(e),
		})
	}
	c.largeNews = nil
	return out
}

// largeConfig is empty without a file with limits.
func (s *Server) largeConfig(ctx context.Context) (cfg codelimits.Config, err error) {
	if s.opts.LimitsFile == "" {
		return cfg, nil
	}
	file, err := codelimits.Open(s.opts.LimitsFile)
	if err == nil {
		cfg, err = file.Load(ctx)
	}
	if err != nil {
		return cfg, invalid("%s", cleanText(err.Error(), maxGitLine))
	}
	return cfg, nil
}

// largeLook reads the limits in force and the stamp of the repository. It reads no file of the repository.
func (s *Server) largeLook(ctx context.Context, root, project string) (largeState, error) {
	cfg, err := s.largeConfig(ctx)
	if err != nil {
		return largeState{}, err
	}
	state := largeState{limits: cfg.For(project)}
	set, err := json.Marshal(cfg)
	if err != nil {
		return largeState{}, err
	}
	if !state.limits.On(codelimits.Display) {
		state.key = "off"
		return state, nil
	}
	state.stamp, err = s.large().Stamp(ctx, root, state.limits.Skip())
	if err != nil {
		return largeState{}, gitError(err)
	}
	if state.stamp != "" {
		state.key = state.stamp + revision(string(set))
	}
	return state, nil
}

func (s *Server) large() overview.Large {
	l := overview.Large{Host: largeHost(githost.Background)}
	if s.opts.CacheDir != "" {
		l.Dir = filepath.Join(s.opts.CacheDir, "large")
	}
	return l
}

// largeAnswer measures root if it has changed, one repository at a time as counting code does.
func (s *Server) largeAnswer(ctx context.Context, root string, state largeState, all string) (api.OverviewLarge, error) {
	if !state.limits.On(codelimits.Display) {
		return api.OverviewLarge{Off: true, Revision: "off"}, nil
	}
	result, err := s.largeMeasure(ctx, root, state)
	if err != nil {
		return api.OverviewLarge{}, err
	}
	return largeList(result, state.limits, all), nil
}

func (s *Server) largeMeasure(ctx context.Context, root string, state largeState) (codemetrics.Result, error) {
	result, known := s.large().Known(root, state.stamp)
	if known {
		return result, nil
	}
	release, err := s.countTurn(ctx)
	if err != nil {
		return result, err
	}
	defer release()
	// Another client may have measured it while this one waited.
	if result, known = s.large().Known(root, state.stamp); known {
		return result, nil
	}
	return s.large().Measure(ctx, root, state.limits.Skip(), state.stamp)
}

// watchLarge looks at the repositories that attached clients have asked about, one after the other, and tells them when
// an answer changes.
func (s *Server) watchLarge() {
	defer s.paneWork.Done()
	defer s.guard("large files")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.quit
		cancel()
	}()
	every := s.opts.LargeEvery
	if every == 0 {
		every = largeEvery
	}
	pause := every
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		case <-s.largeNow: // the limits have been changed
		}
		start := time.Now()
		s.lookAtLarge(ctx)
		pause = max(every, largeRest*time.Since(start))
	}
}

func (s *Server) lookAtLarge(ctx context.Context) {
	type target struct{ root, project string }
	wanted := map[target]map[*client]map[largeKey]largeWatch{}
	s.mu.Lock()
	for c := range s.clients {
		for key, w := range c.large {
			t := target{w.root, w.project}
			if wanted[t] == nil {
				wanted[t] = map[*client]map[largeKey]largeWatch{}
			}
			if wanted[t][c] == nil {
				wanted[t][c] = map[largeKey]largeWatch{}
			}
			wanted[t][c][key] = w
		}
	}
	s.mu.Unlock()
	for t, clients := range wanted {
		if ctx.Err() != nil {
			return
		}
		if !validDir(t.root) {
			continue // gone, or not there right now
		}
		state, err := s.largeLook(ctx, t.root, t.project)
		if err != nil {
			continue
		}
		var answer *api.OverviewLarge
		for c, watches := range clients {
			for key, w := range watches {
				if state.key != "" && w.key == state.key {
					continue
				}
				if answer == nil {
					out, err := s.largeAnswer(ctx, t.root, state, "")
					if err != nil {
						break
					}
					answer = &out
				}
				s.tellLarge(c, key, state.key, *answer)
			}
		}
	}
}

func (s *Server) tellLarge(c *client, key largeKey, stateKey string, now api.OverviewLarge) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := c.large[key]
	if !ok {
		return
	}
	changed := w.revision != now.Revision
	w.key, w.revision = stateKey, now.Revision
	c.large[key] = w
	if !changed {
		return
	}
	e := w.event
	e.Large = &api.OverviewLargeNews{
		Repo: w.event.Large.Repo, Revision: now.Revision, Off: now.Off, Files: now.Files, Functions: now.Functions,
	}
	c.largeNews = append(c.largeNews, e)
	poke(c.wake)
}
