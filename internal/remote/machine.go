// Package remote keeps the directory of saved machines and reaches qcrew on
// another machine through the installed ssh. It never sees or stores
// credentials.
//
// Parts of it follow herdr (src/client/endpoint/catalog.rs, src/remote/args.rs,
// src/remote/attach.rs, Apache-2.0), see THIRD_PARTY_NOTICES.md.
package remote

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// MaxMachines is how many machines can be saved.
	MaxMachines = 64
	maxName     = 128
	maxTarget   = 1024
)

// Machine is a saved machine.
type Machine struct {
	ID      string `json:"id"` // opaque, stays when the machine is renamed
	Name    string `json:"name"`
	Target  string `json:"target"` // as ssh takes it
	Session string `json:"session"`
	Enabled bool   `json:"enabled"`
	// SSHConfig is the absolute path of the file ssh reads for it, "" for its usual ones.
	SSHConfig string `json:"ssh_config,omitempty"`
	// NoAutoUpdate keeps qcrew there from being updated by itself, whatever the settings say.
	NoAutoUpdate bool `json:"no_auto_update,omitempty"`
}

// CheckTarget accepts what can be handed to ssh as a destination.
func CheckTarget(target string) error {
	switch {
	case strings.TrimSpace(target) == "":
		return errors.New("the SSH target is empty")
	case strings.HasPrefix(target, "-"):
		return errors.New("the SSH target must not start with '-'")
	case len(target) > maxTarget || !plain(target):
		return fmt.Errorf("the SSH target must be at most %d bytes and contain no control characters", maxTarget)
	}
	authority := strings.TrimPrefix(target, "ssh://")
	if at := strings.LastIndexByte(authority, '@'); at >= 0 && strings.ContainsRune(authority[:at], ':') {
		return errors.New("the SSH target must not contain a password")
	}
	return nil
}

func plain(s string) bool { return utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl) }

func checkName(name string) error {
	if name == "" || len(name) > maxName || !plain(name) {
		return fmt.Errorf("the name of a machine must have 1 to %d bytes and no control characters", maxName)
	}
	return nil
}

func (m Machine) validate(l store.Layout) error {
	if len(m.ID) != 32 || strings.Trim(m.ID, "0123456789abcdef") != "" {
		return fmt.Errorf("invalid machine id %q", m.ID)
	}
	if err := checkName(m.Name); err != nil {
		return err
	}
	if err := CheckTarget(m.Target); err != nil {
		return err
	}
	if m.SSHConfig != "" {
		if err := checkConfigPath(m.SSHConfig); err != nil {
			return err
		}
	}
	_, err := session.Open(l, m.Session) // checks the name
	return err
}

// DefaultName is the name of a machine that is given none.
func DefaultName(target, sessionName string) string {
	if sessionName == session.Default {
		return Host(target)
	}
	return Host(target) + "/" + sessionName
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
