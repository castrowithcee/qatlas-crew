package server

import (
	"os"
	"runtime"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodIntegrationList] = handle((*client).integrationList)
	methods[api.MethodIntegrationPreview] = handle((*client).integrationPreview)
	methods[api.MethodIntegrationInstall] = handle((*client).integrationInstall)
	methods[api.MethodIntegrationRemove] = handle((*client).integrationRemove)
}

// refusal is an error whose reason the caller gets.
type refusal struct{ error }

func (refusal) Is(target error) bool { return target == state.ErrInvalid }

// onAgentFiles runs fn alone, in a goroutine of its own, so that a slow disk
// holds up no other request.
func (c *client) onAgentFiles(fn func(integration.Env) (any, error)) (any, error) {
	return deferred(func() (any, error) {
		c.s.integrationMu.Lock()
		defer c.s.integrationMu.Unlock()
		return fn(c.s.agentEnv())
	}), nil
}

// serverEnv is the environment of the server itself, see agentEnv.
func (s *Server) serverEnv() integration.Env {
	environ := s.opts.Environ
	if environ == nil {
		environ = os.Environ()
	}
	return integration.FromEnviron(runtime.GOOS, environ)
}

func (c *client) integrationList(none) (any, error) {
	return c.onAgentFiles(func(e integration.Env) (any, error) {
		out := api.Integrations{Integrations: []api.Integration{}}
		for _, s := range integration.Statuses(e) {
			out.Integrations = append(out.Integrations, api.Integration{
				ID: s.ID, Name: s.Name, State: string(s.State), Dir: s.Dir, Problem: s.Problem, Missing: !s.Found,
			})
		}
		return out, nil
	})
}

func (c *client) integrationPreview(p api.IntegrationPlan) (any, error) {
	return c.changeFiles(func(e integration.Env) ([]integration.Change, error) {
		return integration.Preview(e, p.ID, p.Remove)
	})
}

func (c *client) integrationInstall(p api.IntegrationRef) (any, error) {
	return c.changeFiles(func(e integration.Env) ([]integration.Change, error) { return integration.Install(e, p.ID) })
}

func (c *client) integrationRemove(p api.IntegrationRef) (any, error) {
	return c.changeFiles(func(e integration.Env) ([]integration.Change, error) { return integration.Remove(e, p.ID) })
}

func (c *client) changeFiles(fn func(integration.Env) ([]integration.Change, error)) (any, error) {
	return c.onAgentFiles(func(e integration.Env) (any, error) {
		changes, err := fn(e)
		if err != nil {
			return nil, refusal{err}
		}
		out := api.IntegrationFiles{Files: []api.IntegrationFile{}}
		for _, f := range changes {
			out.Files = append(out.Files, api.IntegrationFile{Path: f.Path, Action: string(f.Action), Backup: f.Backup})
		}
		return out, nil
	})
}
