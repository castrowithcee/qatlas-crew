package server

import "runtime"

// The directory of a pane is what the system says about its program and what
// the program has reported itself. On Linux and macOS the system comes first:
// a directory reported through ssh is one of another machine. On Windows the
// report does, because PowerShell tracks its directory on its own.

// directory asks the system where the program is and returns the directory of
// the pane. The caller holds no lock.
func (p *pane) directory() string {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	var found string
	if term != nil {
		found = term.Dir()
	}
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if validDir(found) {
		p.systemDir = found // stays known after the program has ended
	}
	return p.knownDir()
}

// lastDir is directory without asking the system.
func (p *pane) lastDir() string {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.knownDir()
}

// knownDir is called with p.infoMu held.
func (p *pane) knownDir() string {
	first, second := p.systemDir, p.reportedDir
	if runtime.GOOS == "windows" {
		first, second = second, first
	}
	switch {
	case first != "":
		return first
	case second != "":
		return second
	}
	return p.info.Dir // where it was started
}

// readDirs brings the directories of all panes up to date.
func (s *Server) readDirs() {
	s.mu.Lock()
	panes := make([]*pane, 0, len(s.panes))
	for _, p := range s.panes {
		panes = append(panes, p)
	}
	s.mu.Unlock()
	for _, p := range panes {
		p.directory()
	}
	s.followNames(s.homeDirs())
}
