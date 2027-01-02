package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/sudosftp"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

const (
	// sudoPatience is how long starting sudo may take, with all its questions.
	sudoPatience = 5 * time.Minute
	// sudoGrace is how long an operation under way may still take when sudo ends, so that it leaves nothing behind.
	sudoGrace = 2 * time.Second
	// maxPassword is what sudo itself reads at most.
	maxPassword = 1023
)

var (
	errNoRights        = errors.New("no rights")
	errSudoWrong       = errors.New("sudo did not take the password")
	errSudoUnavailable = errors.New("sudo cannot be used")
	errSudoClosed      = errors.New("sudo is not open on this connection")
)

// SudoOptions replace how sudo is started and how long a minute of it is.
type SudoOptions struct {
	Starter sudosftp.Starter // nil for this machine
	Minute  time.Duration
}

// sudo is what one connection has of the rights of root: the SFTP service of the system behind sudo, which nothing
// but the requests of this connection that ask for it can reach.
type sudo struct {
	mu      sync.Mutex
	attempt *sudoAttempt // nil unless sudo is starting
	grant   *sudoGrant   // nil unless sudo is open
	// spent were opened for one request, which still runs.
	spent map[*sudoGrant]bool
}

// sudoAttempt is one start of sudo. Each question is news for the request that waits, and so is the end.
type sudoAttempt struct {
	keep    string
	cancel  context.CancelFunc
	news    chan sudoNews // capacity 1
	answers chan []byte   // capacity 1
	asking  *api.SudoState
}

type sudoNews struct {
	state api.SudoState
	err   error
}

// sudoGrant is an open service.
type sudoGrant struct {
	keep   string
	until  time.Time // zero for the end of the connection
	timer  *time.Timer
	files  *files.Elevated
	stream io.Closer
	work   sync.WaitGroup // operations; added to only while client.sudo holds the grant
	once   sync.Once
	// asked are the questions for folders where others may write, by name. client.sudo.mu guards it.
	asked map[string][]files.Shared
	// over ends when the grant does, before the service, so that an operation that takes long can stop.
	over context.Context
	end  context.CancelFunc
}

func init() {
	methods[api.MethodSudoStart] = handle((*client).sudoStart)
	methods[api.MethodSudoAnswer] = (*client).sudoAnswer
	methods[api.MethodSudoState] = handle((*client).sudoState)
	methods[api.MethodSudoStop] = handle((*client).sudoStop)
	errorCodes = append(errorCodes, []struct {
		err  error
		code string
	}{
		{errNoRights, api.CodeNoRights}, {errSudoWrong, api.CodeSudoWrong},
		{errSudoUnavailable, api.CodeSudoUnavailable}, {errSudoClosed, api.CodeSudoClosed},
		{files.ErrInArchive, api.CodeArchiveReadOnly}, {files.ErrArchiveDamaged, api.CodeArchiveDamaged},
		{files.ErrArchivePassword, api.CodeArchiveEncrypted}, {files.ErrArchiveTooLarge, api.CodeArchiveTooLarge},
	}...)
}

// because is an error of a kind with a text of its own.
type because struct {
	kind error
	text string
}

func (b because) Error() string { return b.text }
func (b because) Unwrap() error { return b.kind }

// sudoMissing says why sudo cannot help on this machine, nil if it may.
func sudoMissing() error {
	if runtime.GOOS == "windows" {
		return because{errSudoUnavailable, "there is no sudo on Windows"}
	}
	if os.Geteuid() == 0 {
		return because{errSudoUnavailable, "the server has the rights of root already"}
	}
	if _, err := exec.LookPath("sudo"); err != nil {
		return because{errSudoUnavailable, sudosftp.ErrNoSudo.Error()}
	}
	return nil
}

// sudoLimit is how long sudo stays open, 0 without a limit.
func (s *Server) sudoLimit(keep string) (time.Duration, bool) {
	minute := time.Minute
	if s.opts.Sudo.Minute > 0 {
		minute = s.opts.Sudo.Minute
	}
	limit, ok := map[string]time.Duration{
		api.SudoOnce: minute, api.SudoFiveMinutes: 5 * minute, api.SudoFifteenMinutes: 15 * minute, api.SudoConnection: 0,
	}[keep]
	return limit, ok
}

func (c *client) sudoStart(p api.SudoStart) (any, error) {
	c.s.mu.Lock()
	attached := c.attached
	c.s.mu.Unlock()
	if !attached {
		return nil, errNotAttached
	}
	if _, ok := c.s.sudoLimit(p.Keep); !ok {
		return nil, invalid("keep is needed")
	}
	if err := sudoMissing(); err != nil {
		return nil, err
	}
	end := c.takeSudo()
	ctx, cancel := context.WithTimeout(context.Background(), sudoPatience)
	a := &sudoAttempt{keep: p.Keep, cancel: cancel, news: make(chan sudoNews, 1), answers: make(chan []byte, 1)}
	c.sudo.mu.Lock()
	c.sudo.attempt = a
	c.sudo.mu.Unlock()
	c.s.clientWork.Add(1)
	go func() {
		defer c.s.clientWork.Done()
		defer c.s.guard("starting sudo")
		defer cancel()
		end()
		c.runSudo(ctx, a)
	}()
	return c.sudoNews(a), nil
}

// sudoNews waits for what sudo says next.
func (c *client) sudoNews(a *sudoAttempt) deferred {
	return func() (any, error) {
		select {
		case n := <-a.news:
			return n.state, n.err
		case <-c.done:
			return nil, errStopping // nobody hears this
		}
	}
}

func (c *client) runSudo(ctx context.Context, a *sudoAttempt) {
	ask := func(asking context.Context, q sudosftp.Question) ([]byte, error) { return c.askSudo(asking, a, q) }
	stream, err := sudosftp.Open(ctx, sudosftp.Options{Starter: c.s.opts.Sudo.Starter, Ask: ask})
	var service *files.Elevated
	if err == nil {
		stop := context.AfterFunc(ctx, func() { _ = stream.Close() })
		service, err = files.NewElevated(stream)
		if !stop() {
			err = context.Cause(ctx)
		}
	}
	c.sudo.mu.Lock()
	a.asking = nil
	select {
	case unread := <-a.answers:
		clear(unread)
	default:
	}
	if c.sudo.attempt == a {
		c.sudo.attempt = nil
	} else if err == nil {
		err = context.Canceled
	}
	news := sudoNews{err: sudoFailed(err)}
	if err == nil {
		news.state = c.openSudo(a.keep, stream, service)
	}
	c.sudo.mu.Unlock()
	if err != nil && stream != nil {
		_ = stream.Close()
	}
	select {
	case a.news <- news:
	default: // a question nobody has read yet
	}
}

// askSudo passes a question of sudo to the client and waits for the answer.
func (c *client) askSudo(ctx context.Context, a *sudoAttempt, q sudosftp.Question) ([]byte, error) {
	state := api.SudoState{Status: api.SudoAsksConsent, Keep: a.keep}
	if q.Password {
		state.Status, state.Again = api.SudoAsksPassword, q.Again
	}
	c.sudo.mu.Lock()
	a.asking = &state
	c.sudo.mu.Unlock()
	select {
	case a.news <- sudoNews{state: state}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case password := <-a.answers:
		return password, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// sudoFailed keeps what sudo said out of the answer: it is text of another program, which may quote anything.
func sudoFailed(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sudosftp.ErrWrong):
		return errSudoWrong
	case errors.Is(err, context.Canceled):
		return because{errSudoClosed, "sudo was ended"}
	case errors.Is(err, context.DeadlineExceeded):
		return because{errSudoClosed, "sudo waited too long for an answer"}
	}
	for _, kind := range []error{
		sudosftp.ErrNotAllowed, sudosftp.ErrNoSudo, sudosftp.ErrNoServer, sudosftp.ErrRoot, sudosftp.ErrUnsupported,
	} {
		if errors.Is(err, kind) {
			return because{errSudoUnavailable, kind.Error()}
		}
	}
	return because{errSudoUnavailable, sudosftp.ErrFailed.Error()}
}

// sudoAnswer is no handle: what that says about malformed arguments may quote them.
func (c *client) sudoAnswer(raw json.RawMessage) (any, error) {
	defer clear(raw)
	var p api.SudoAnswer
	if len(raw) > 0 && json.Unmarshal(raw, &p) != nil || len(p.Password) > maxPassword || bytes.ContainsAny(p.Password, "\r\n\x00") {
		clear(p.Password)
		return nil, invalid("not a usable password")
	}
	c.sudo.mu.Lock()
	defer c.sudo.mu.Unlock()
	a := c.sudo.attempt
	if a == nil || a.asking == nil {
		clear(p.Password)
		return nil, because{errSudoClosed, "sudo asks for nothing any more"}
	}
	if a.asking.Status == api.SudoAsksPassword && len(p.Password) == 0 {
		return nil, invalid("sudo wants a password")
	}
	a.asking = nil
	a.answers <- p.Password
	return c.sudoNews(a), nil
}

func (c *client) sudoState(none) (any, error) {
	c.sudo.mu.Lock()
	defer c.sudo.mu.Unlock()
	if a := c.sudo.attempt; a != nil && a.asking != nil {
		return *a.asking, nil
	}
	if g := c.sudo.grant; g != nil && !g.expired(time.Now()) {
		return g.state(), nil
	}
	return api.SudoState{Status: api.SudoClosed}, nil
}

func (c *client) sudoStop(none) (any, error) {
	end := c.takeSudo()
	c.sudo.mu.Lock()
	spent := slices.Collect(maps.Keys(c.sudo.spent))
	c.sudo.mu.Unlock()
	return deferred(func() (any, error) {
		c.texts.dropElevated()
		end()
		for _, g := range spent {
			c.endSudo(g)
		}
		return nil, nil
	}), nil
}

// takeSudo takes what the connection has of sudo, so that no request can use it any more. The function it returns
// ends it, which may take sudoGrace.
func (c *client) takeSudo() (end func()) {
	c.sudo.mu.Lock()
	defer c.sudo.mu.Unlock()
	a, g := c.sudo.attempt, c.sudo.grant
	c.sudo.attempt, c.sudo.grant = nil, nil
	return func() {
		if a != nil {
			a.cancel()
		}
		if g != nil {
			c.endSudo(g)
		}
	}
}

// openSudo gives the connection the service. The caller holds sudo.mu and clientWork.
func (c *client) openSudo(keep string, stream io.Closer, service *files.Elevated) api.SudoState {
	g := &sudoGrant{keep: keep, files: service, stream: stream}
	g.over, g.end = context.WithCancel(context.Background())
	if limit, _ := c.s.sudoLimit(keep); limit > 0 {
		g.until = time.Now().Add(limit)
		g.timer = time.AfterFunc(limit, func() { c.endSudo(g) })
	}
	c.sudo.grant = g
	c.s.log.Info("sudo opened", "client", c.id, "keep", keep)
	c.s.clientWork.Add(1)
	go func() {
		defer c.s.clientWork.Done()
		service.Wait() // also if it ends on its own
		c.endSudo(g)
	}()
	return g.state()
}

// endSudo ends the service of g. It returns when the service has been told to end.
func (c *client) endSudo(g *sudoGrant) {
	c.sudo.mu.Lock()
	if c.sudo.grant == g {
		c.sudo.grant = nil
	}
	delete(c.sudo.spent, g)
	c.sudo.mu.Unlock()
	if g.keep != api.SudoOnce { // else what it was opened for may still be on its way
		c.texts.dropElevated()
	}
	g.end()
	g.once.Do(func() {
		if g.timer != nil {
			g.timer.Stop()
		}
		waitTimeout(&g.work, sudoGrace)
		_ = g.stream.Close()
		c.s.log.Info("sudo ended", "client", c.id)
	})
}

// expired also looks at the wall clock, because timers stand still while the machine sleeps.
func (g *sudoGrant) expired(now time.Time) bool {
	return !g.until.IsZero() && (now.After(g.until) || now.Round(0).After(g.until.Round(0)))
}

func (g *sudoGrant) state() api.SudoState {
	out := api.SudoState{Status: api.SudoOpen, Keep: g.keep}
	if !g.until.IsZero() {
		out.LeftMS = max(1, time.Until(g.until).Milliseconds())
	}
	return out
}

// holdSudo takes the rights of root for one operation, if they are open on this connection. releaseSudo has to follow.
func (c *client) holdSudo() (*sudoGrant, error) {
	c.sudo.mu.Lock()
	g := c.sudo.grant
	if g == nil || g.expired(time.Now()) {
		c.sudo.mu.Unlock()
		if g != nil {
			c.endSudo(g)
		}
		return nil, errSudoClosed
	}
	defer c.sudo.mu.Unlock()
	g.work.Add(1)
	if g.keep == api.SudoOnce {
		c.sudo.grant = nil
		if c.sudo.spent == nil {
			c.sudo.spent = map[*sudoGrant]bool{}
		}
		c.sudo.spent[g] = true
	}
	return g, nil
}

func (c *client) releaseSudo(g *sudoGrant) {
	g.work.Done()
	if g.keep == api.SudoOnce {
		c.endSudo(g)
	}
}

// withSudo runs one operation with the rights of root.
func (c *client) withSudo(fn func(*files.Elevated) error) error {
	g, err := c.holdSudo()
	if err != nil {
		return err
	}
	question, err := c.askShared(g, fn(g.files))
	if question {
		c.returnSudo(g)
		return err
	}
	c.releaseSudo(g)
	if errors.Is(err, files.ErrEnded) {
		return because{errSudoClosed, "sudo ended before the file was done"}
	}
	return err
}

// spendSudo ends a sudo that was opened for one request, although the request did not need it.
func (c *client) spendSudo() {
	c.sudo.mu.Lock()
	g := c.sudo.grant
	c.sudo.mu.Unlock()
	if g != nil && g.keep == api.SudoOnce {
		c.endSudo(g)
	}
}
