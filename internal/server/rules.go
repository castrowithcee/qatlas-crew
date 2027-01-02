package server

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const ruleEvery = 30 * time.Minute

// rulesURL returns where detection rules come from, "" if none are fetched.
func (s *Server) rulesURL() string {
	cfg := config.Default()
	if s.settings != nil {
		cfg = s.settings.Config()
	}
	if !cfg.AgentRulesUpdate {
		return ""
	}
	return cfg.AgentRulesURL
}

// watchRules fetches new detection rules at the start, then regularly and when
// the settings name another source, until the stop.
func (s *Server) watchRules() {
	defer s.paneWork.Done()
	defer s.guard("agent rules update")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.quit
		cancel()
	}()
	every := s.opts.RuleEvery
	if every <= 0 {
		every = ruleEvery
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	failing := false
	for {
		addr := s.rulesURL()
		if addr != "" {
			err := s.opts.Agents.Update(ctx, s.opts.RuleClient, addr)
			if ctx.Err() != nil {
				return
			}
			if err != nil && !failing { // the error can quote a download
				s.log.Warn("agent rules could not all be updated, those in use stay")
			}
			failing = err != nil
		}
		if !s.nextRuleFetch(tick.C, addr) {
			return
		}
	}
}

// nextRuleFetch waits for the next fetch. It returns false at the stop.
func (s *Server) nextRuleFetch(tick <-chan time.Time, last string) bool {
	for {
		select {
		case <-s.quit:
			return false
		case <-tick:
			return true
		case <-s.ruleWake:
			if s.rulesURL() != last {
				return true
			}
		}
	}
}

// startWatching starts the work that goes on beside the clients until the server stops.
func (s *Server) startWatching() {
	s.paneWork.Add(1)
	go s.watchGit()
	s.paneWork.Add(1)
	go s.watchLarge()
	s.paneWork.Add(1)
	go s.watchWork()
	if s.opts.RenewNode {
		s.paneWork.Add(1)
		go s.renewNodeAtStart()
	}
	if s.opts.RuleClient != nil {
		s.paneWork.Add(1)
		go s.watchRules()
	}
}
