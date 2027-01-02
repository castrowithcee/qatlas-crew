package proto

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Version is the protocol version this build speaks, MinVersion the oldest it
// still accepts.
const (
	Version    = 1
	MinVersion = 1
)

// Capabilities defined by this version.
const (
	// CapScreenDelta allows screen frames as changes against a base revision.
	CapScreenDelta = "screen.delta"
	// CapPixelMouse lets screen frames say that a program wants the mouse in
	// pixels. An older peer would reject the flag.
	CapPixelMouse = "screen.pixel-mouse"
	// CapAllKeys lets screen frames say that a program wants every key as an
	// escape code.
	CapAllKeys = "screen.all-keys"
	// CapScreenImages allows image and placements frames.
	CapScreenImages = "screen.images"
	// CapScreenLinks lets screen frames carry the hyperlinks of their cells.
	CapScreenLinks = "screen.links"
	// CapCursorDefault lets screen frames say that the cursor has the shape of
	// the terminal of the user. An older peer would reject the value.
	CapCursorDefault = "screen.cursor-default"
	// CapScreenMatches lets screen frames mark what a search found. An older
	// peer would reject the attributes.
	CapScreenMatches = "screen.matches"
	// CapPasteGuard lets a paste ask to be refused instead of passed on
	// unbracketed with control characters. An older peer ignores the request.
	CapPasteGuard = "pane.paste-guard"
	// CapPasteAtPrompt lets a paste ask to be refused unless the shell of the
	// pane waits for a command. An older peer ignores the request.
	CapPasteAtPrompt = "pane.paste-prompt"
	// CapNotify lets the server hand a client notifications to show and answer.
	CapNotify = "notify.show"
	// CapPasteImage lets a client on another machine send an image that the
	// server keeps as a file and pastes the path of.
	CapPasteImage = "pane.paste-image"
	// CapBackground lets a client go into the background, where it gets events
	// but no screens.
	CapBackground = "client.background"
	// CapHandover lets the server tell a client that another server is about to
	// take over the session, see the package comment.
	CapHandover = "server.handover"
	// CapPaneInset lets a client keep columns at the right of a pane free, for
	// what it shows there.
	CapPaneInset = "pane.inset"
	// CapPaneInsetRows lets a client keep rows at the bottom of a pane free too.
	// An older peer ignores them.
	CapPaneInsetRows = "pane.inset-rows"
	// CapTransfer means that the server copies files and folders to and from
	// other machines, see the methods "files.transfer".
	CapTransfer = "files.transfer"
	// CapFileSums means that the server computes checksums of its files, so
	// that folders can be compared without their contents, see the method
	// "files.sum" of package api.
	CapFileSums = "files.sum"
	// CapFilesReadable means that the server says which of its files can be
	// read, without reading them, see the method "files.readable" of package
	// api. Comparing needs it, so that unread files do not count as the same.
	CapFilesReadable = "files.readable"
	// CapScripts means that the server keeps a script of a client on another
	// machine as a file, see the methods "script" of package api.
	CapScripts = "script.keep"
	// CapTabKinds means that there are tabs without a terminal, and that the client
	// draws them itself. For any other client they are panes that did not start.
	CapTabKinds = "tab.kinds"
	// CapTabMirrors means that a tab can show the terminal of a tab in another space,
	// and that the client draws the pane it names there. For a client that only knows
	// CapTabKinds it is a tab of an unknown kind, and the view has no pane there.
	CapTabMirrors = "tab.mirrors"
	// CapTabDiffs means that there are tabs for diffs, of which the server knows
	// only the folder. For a client that only knows CapTabKinds it is a tab of an
	// unknown kind.
	CapTabDiffs = "tab.diffs"
	// CapFilesUndo means that the server takes back changes of files that this
	// connection made, see the method "files.undo" of package api. Without it no
	// answer names one to take back.
	CapFilesUndo = "files.undo"
	// CapFilesTrash means that the server knows the trash of its machine, see the
	// methods "files.trash" of package api.
	CapFilesTrash = "files.trash"
	// CapFilesUsage means that the server counts what takes the room in a folder,
	// see the methods "files.usage" of package api.
	CapFilesUsage = "files.usage"
	// CapFilesSearches means that a connection can have several searches of files at a
	// time, each with a name, see "files.find" of package api.
	CapFilesSearches = "files.searches"
	// CapFilesSearch means that the server searches a folder or its whole machine and
	// gives the hits meanwhile, see the methods "files.search" of package api.
	CapFilesSearch = "files.search"
	// CapFilesRenameMany means that the server knows the method "files.rename.many".
	CapFilesRenameMany = "files.rename.many"
	// CapFilesCopy means that the server copies and moves files within its machine
	// by itself, see the method "files.copy" of package api.
	CapFilesCopy = "files.copy"
	// CapFilesText means that the server reads and saves texts in parts, and keeps
	// drafts by what has changed, see the methods "files.text" of package api.
	CapFilesText = "files.text"
	// CapFilesArchive means that "files.list" and "files.read" lead into archives, see
	// package api.
	CapFilesArchive = "files.archive"
	// CapFilesPermissions means that the server knows the methods "files.permissions" of
	// package api, which one on Windows refuses.
	CapFilesPermissions = "files.permissions"
	// CapFilesSecurity means that the server knows the methods "files.security" of
	// package api, which only one on Windows does not refuse.
	CapFilesSecurity = "files.security"
	// CapFilesSudo means that the methods that create, rename, move, copy, delete and
	// list files, "files.undo" and those for the trash take a request for the sudo of the
	// connection, and that their answers say what it would help with.
	CapFilesSudo = "files.sudo"
	// CapGitBlame means that the server tells who changed each line of a file, see
	// the methods "git.blame" of package api.
	CapGitBlame = "git.blame"
	// CapGitClone means that the server clones repositories, see "git.clone".
	CapGitClone = "git.clone"
	// CapGitClones means that the server says which clones run, see "git.clones".
	CapGitClones = "git.clones"
	// CapGitCompare means that the server compares two commits or branches.
	CapGitCompare = "git.compare"
	// CapPanePaths means that the server finds the files and folders that the screen
	// of a pane names, see the method "pane.paths" of package api.
	CapPanePaths = "pane.paths"
	// CapLargeFiles means that the server knows the method "overview.large" and sends
	// news about the repositories that a client has asked about.
	CapLargeFiles = "overview.large"
	// CapLargeLimits means that the server knows the methods "overview.limits" and
	// "overview.limits.set".
	CapLargeLimits = "overview.limits"
	// CapLargeTell means that the server can tell an agent by itself which files have become too long, and that the
	// client says with "prompt.drafts" where it holds text for an agent.
	CapLargeTell = "overview.tell"
)

// CodeHandshakeFailed is the error code of a refused negotiation.
const CodeHandshakeFailed = "handshake_failed"

const (
	helloLimit  = 64 << 10
	maxCaps     = 64
	maxCapName  = 64
	maxProgram  = 128
	maxOS       = 32
	kindHello   = "hello"
	kindWelcome = "welcome"
)

// ErrVersion means the two sides have no version in common.
var ErrVersion = errors.New("proto: no common protocol version")

// Hello is the negotiation message. The client sends kind "hello", the server
// answers kind "welcome" with the agreed version and capabilities.
type Hello struct {
	Kind         string   `json:"kind"`
	Version      int      `json:"version"`
	MinVersion   int      `json:"min_version"`
	Capabilities []string `json:"capabilities"`
	Program      string   `json:"program"` // program version of the sender
	// OS is the operating system of the server's machine, a value of
	// runtime.GOOS. A client and an older server leave it out.
	OS string `json:"os,omitempty"`
}

func (h *Hello) validate(kind string) error {
	bad := func(why string) error { return fmt.Errorf("%w: hello %s", ErrBadMessage, why) }
	switch {
	case h.Kind != kind:
		return bad("has the wrong kind")
	case h.MinVersion < 1 || h.Version < h.MinVersion:
		return bad("has an invalid version range")
	case len(h.Capabilities) > maxCaps || len(h.Program) > maxProgram || len(h.OS) > maxOS:
		return bad("is too long")
	}
	for _, c := range h.Capabilities {
		if c == "" || len(c) > maxCapName {
			return bad("has an invalid capability")
		}
	}
	return nil
}

// Agreed is the outcome of a negotiation.
type Agreed struct {
	Version      int
	Capabilities []string // sorted, only those both sides have
	Peer         string   // program version of the other side
	PeerOS       string   // operating system of the server, empty if unknown
}

// Has reports whether a capability was agreed.
func (a Agreed) Has(c string) bool { return slices.Contains(a.Capabilities, c) }

func agree(local, remote *Hello) (Agreed, error) {
	v := min(local.Version, remote.Version)
	if v < max(local.MinVersion, remote.MinVersion) {
		return Agreed{}, ErrVersion
	}
	var common []string
	for _, c := range local.Capabilities {
		if slices.Contains(remote.Capabilities, c) && !slices.Contains(common, c) {
			common = append(common, c)
		}
	}
	slices.Sort(common)
	return Agreed{Version: v, Capabilities: common, Peer: remote.Program, PeerOS: remote.OS}, nil
}

func writeJSON(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return WriteFrame(w, FrameControl, b)
}

// readNegotiation reads the first control frame. A peer that refuses sends an
// error message, which comes back as the returned *Error.
func readNegotiation(r io.Reader, kind string) (*Hello, error) {
	t, p, err := readFrame(r, helloLimit)
	if err != nil {
		return nil, err
	}
	if t != FrameControl {
		return nil, fmt.Errorf("%w: expected %s", ErrBadFrame, kind)
	}
	if m, err := DecodeMessage(p); err == nil && m.Kind == KindError {
		return nil, m.Error
	}
	var h Hello
	if err := json.Unmarshal(p, &h); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadMessage, err)
	}
	return &h, h.validate(kind)
}

// ServerHandshake reads the client's hello and answers it. On failure it tells
// the client why when it can. The caller closes rw on error.
func ServerHandshake(rw io.ReadWriteCloser, local Hello) (*Conn, error) {
	local.Kind = kindWelcome
	if err := local.validate(kindWelcome); err != nil {
		return nil, err
	}
	remote, err := readNegotiation(rw, kindHello)
	if err == nil {
		var a Agreed
		if a, err = agree(&local, remote); err == nil {
			welcome := Hello{Kind: kindWelcome, Version: a.Version, MinVersion: a.Version,
				Capabilities: a.Capabilities, Program: local.Program, OS: local.OS}
			if err = writeJSON(rw, welcome); err != nil {
				return nil, err
			}
			return NewConn(rw, a), nil
		}
	}
	if m, merr := EncodeMessage(&Message{Kind: KindError, Error: &Error{Code: CodeHandshakeFailed, Message: err.Error()}}); merr == nil {
		_ = WriteFrame(rw, FrameControl, m)
	}
	return nil, err
}

// ClientHandshake sends the hello and reads the server's answer. The caller
// closes rw on error.
func ClientHandshake(rw io.ReadWriteCloser, local Hello) (*Conn, error) {
	local.Kind = kindHello
	if err := local.validate(kindHello); err != nil {
		return nil, err
	}
	if err := writeJSON(rw, local); err != nil {
		return nil, err
	}
	w, err := readNegotiation(rw, kindWelcome)
	if err != nil {
		return nil, err
	}
	if w.Version > local.Version || w.Version < local.MinVersion {
		return nil, ErrVersion
	}
	for _, c := range w.Capabilities {
		if !slices.Contains(local.Capabilities, c) {
			return nil, fmt.Errorf("%w: server enabled unknown capability %q", ErrBadMessage, c)
		}
	}
	return NewConn(rw, Agreed{Version: w.Version, Capabilities: w.Capabilities, Peer: w.Program, PeerOS: w.OS}), nil
}
