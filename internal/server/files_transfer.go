package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

// maxUploads bounds the files that one connection has open for their parts.
const maxUploads = 32

func init() {
	methods[api.MethodTransferList] = handle((*client).transferList)
	methods[api.MethodTransferRead] = handle((*client).transferRead)
	methods[api.MethodTransferCheck] = handle((*client).transferCheck)
	methods[api.MethodTransferPut] = handle((*client).transferPut)
	methods[api.MethodTransferPart] = handle((*client).transferPart)
	methods[api.MethodTransferEnd] = handle((*client).transferEnd)
}

// upload is a file of which only a part has arrived.
type upload struct {
	in   *files.Incoming
	tree *files.Tree // its own, for later requests
}

func (u *upload) discard() {
	u.in.Discard()
	_ = u.tree.Close()
}

// uploads are the open files of a connection. They go with it.
type uploads struct {
	mu   sync.Mutex
	over bool
	last uint64
	open map[uint64]*upload
}

func (u *uploads) add(one *upload) (id uint64, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case u.over:
		return 0, errStopping
	case len(u.open) >= maxUploads:
		return 0, invalid("too many files are open on one connection")
	case u.open == nil:
		u.open = map[uint64]*upload{}
	}
	u.last++
	u.open[u.last] = one
	return u.last, nil
}

// find returns an open file, with take for the last time.
func (u *uploads) find(id uint64, take bool) (*upload, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	one := u.open[id]
	if one == nil {
		return nil, invalid("no such file is open on this connection")
	}
	if take {
		delete(u.open, id)
	}
	return one, nil
}

func (u *uploads) end() {
	u.mu.Lock()
	open := u.open
	u.over, u.open = true, nil
	u.mu.Unlock()
	for _, one := range open {
		one.discard()
	}
}

// transferReason says why an entry cannot be copied, without what the system says, which may quote names.
func transferReason(err error) string {
	for _, known := range []error{
		files.ErrReadOnly, files.ErrRights, files.ErrHardLinked, files.ErrExists, files.ErrName, files.ErrOutside,
		files.ErrRoot, files.ErrChanged, files.ErrSpecial, files.ErrOtherKind, files.ErrNoRoom, files.ErrLargeFile,
		files.ErrIncomplete, files.ErrMeanwhile, files.ErrUnfit, files.ErrLeft, files.ErrAside,
	} {
		if errors.Is(err, known) {
			return err.Error()
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "no such file or folder"
	case errors.Is(err, fs.ErrPermission):
		return "no permission"
	}
	return "the system refused it"
}

func (c *client) transferList(p api.TransferList) (any, error) {
	if len(p.Paths) == 0 || len(p.Paths) > api.MaxTransferEntries {
		return nil, invalid("between 1 and %d paths", api.MaxTransferEntries)
	}
	from, err := parseCursor(p.Cursor, len(p.Paths))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		tree, root, err := c.openFiles(p.FilesAt)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		out := api.TransferListed{Root: root, Entries: []api.TransferEntry{}}
		size := 0
		next, err := tree.Walk(ctx, p.Paths, from, func(e files.Walked) bool {
			wire := api.TransferEntry{
				Index: e.Index, Path: e.Path, Kind: string(e.Kind), Size: e.Size, Revision: e.Revision,
				Modified: nanos(e.Modified), Mode: uint32(e.Mode), Target: e.Target,
			}
			if e.Problem != nil {
				wire.Reason = transferReason(e.Problem)
			}
			b, _ := json.Marshal(wire)
			if size += len(b) + 1; size > maxFilePart && len(out.Entries) > 0 {
				return false
			}
			out.Entries = append(out.Entries, wire)
			return true
		})
		if err != nil {
			return nil, errStopping // only the end of the connection stops a walk
		}
		if next != nil {
			out.Cursor = []byte(strconv.Itoa(next.Index) + ":" + next.Path)
		}
		return out, nil
	})
}

func parseCursor(cursor []byte, paths int) (from files.Place, err error) {
	if len(cursor) == 0 {
		return from, nil
	}
	index, path, ok := bytes.Cut(cursor, []byte(":"))
	from.Index, err = strconv.Atoi(string(index))
	if !ok || err != nil || from.Index < 0 || from.Index >= paths {
		return from, invalid("not a cursor of this list")
	}
	from.Path = string(path)
	return from, nil
}

func nanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func (c *client) transferRead(p api.TransferRead) (any, error) {
	total := 0
	for _, w := range p.Parts {
		if w.Size < 0 || w.Size > api.MaxTransferPart {
			return nil, invalid("a part has at most %d bytes", api.MaxTransferPart)
		}
		total += w.Size
	}
	if total > api.MaxTransferPart || len(p.Parts) > api.MaxTransferEntries {
		return nil, invalid("one request reads at most %d bytes of %d files", api.MaxTransferPart, api.MaxTransferEntries)
	}
	return c.inTree(p.FilesAt, func(tree *files.Tree, _ string) (any, error) {
		out := api.TransferContents{Parts: make([]api.TransferData, len(p.Parts))}
		for i, w := range p.Parts {
			data, err := tree.ReadPart(w.Path, w.Revision, w.Offset, w.Size)
			switch {
			case errors.Is(err, files.ErrChanged):
				out.Parts[i] = api.TransferData{Status: api.TransferChanged, Reason: transferReason(err)}
			case err != nil:
				out.Parts[i] = api.TransferData{Status: api.TransferFailed, Reason: transferReason(err)}
			case len(data) > 0 && allZero(data):
				out.Parts[i] = api.TransferData{Status: api.TransferDone, Zeros: true}
			default:
				out.Parts[i] = api.TransferData{Status: api.TransferDone, Data: data}
			}
		}
		return out, nil
	})
}

var zeros [4096]byte

func allZero(data []byte) bool {
	for ; len(data) > len(zeros); data = data[len(zeros):] {
		if !bytes.Equal(data[:len(zeros)], zeros[:]) {
			return false
		}
	}
	return bytes.Equal(data, zeros[:len(data)])
}

// inFolder runs fn with the folder of a request as a tree of its own, so nothing fn does leaves that folder.
func (c *client) inFolder(at api.FilesAt, fn func(folder *files.Tree, root string) (any, error)) (any, error) {
	return c.inTree(at, func(tree *files.Tree, root string) (any, error) {
		folder, err := tree.Sub(at.Path)
		if err != nil {
			return nil, fileError(err)
		}
		defer func() { _ = folder.Close() }()
		return fn(folder, root)
	})
}

func (c *client) transferCheck(p api.TransferCheck) (any, error) {
	if len(p.Names) > api.MaxTransferEntries {
		return nil, invalid("at most %d names", api.MaxTransferEntries)
	}
	return c.inFolder(p.FilesAt, func(folder *files.Tree, root string) (any, error) {
		out := api.TransferNames{Root: root, Names: make([]api.TransferName, len(p.Names))}
		for i, n := range folder.Free(p.Names) {
			out.Names[i] = api.TransferName{Kind: string(n.Kind), Free: n.Free}
		}
		return out, nil
	})
}

func (c *client) transferPut(p api.TransferPut) (any, error) {
	if len(p.Entries) > api.MaxTransferEntries {
		return nil, invalid("at most %d entries", api.MaxTransferEntries)
	}
	total := 0
	for _, e := range p.Entries {
		total += len(e.Data)
		if e.Size < 0 || len(e.Data) > 0 && int64(len(e.Data)) != e.Size {
			return nil, invalid("the content of a file is not as long as its size")
		}
	}
	if total > api.MaxTransferPart {
		return nil, invalid("one request writes at most %d bytes", api.MaxTransferPart)
	}
	return c.inFolder(p.FilesAt, func(folder *files.Tree, _ string) (any, error) {
		out := api.TransferOutcomes{Entries: make([]api.TransferOutcome, len(p.Entries))}
		for i, e := range p.Entries {
			select {
			case <-c.done: // nobody waits for the rest
				return nil, errStopping
			default:
			}
			out.Entries[i] = c.putEntry(folder, e)
		}
		return out, nil
	})
}

func (c *client) putEntry(folder *files.Tree, e api.TransferNew) api.TransferOutcome {
	a := files.Arrival{Path: e.Path, Size: e.Size, Mode: fs.FileMode(e.Mode), Target: e.Target, Replace: e.Replace, Again: e.Again}
	if e.Modified != 0 {
		a.Modified = time.Unix(0, e.Modified)
	}
	switch {
	case e.Kind == api.FileKindDir && e.Stamp:
		return outcome(folder.StampFolder(a))
	case e.Kind == api.FileKindDir:
		made, err := folder.MakeFolder(a)
		out := outcome(err)
		out.Made = made && err == nil
		return out
	case e.Kind == api.FileKindLink:
		return outcome(folder.MakeLink(a))
	case e.Kind != api.FileKindFile:
		return outcome(files.ErrSpecial)
	case e.Size > 0 && len(e.Data) == 0 && !e.Zeros:
		return c.openUpload(folder, a)
	}
	return outcome(makeFile(folder, a, e.Data))
}

// makeFile makes a file whose content is there as a whole. Without data all its bytes are zero.
func makeFile(folder *files.Tree, a files.Arrival, data []byte) error {
	in, err := folder.Begin(a)
	if err != nil {
		return err
	}
	if len(data) > 0 {
		err = in.Write(data, 0)
	} else if a.Size > 0 {
		err = in.Zeros(a.Size, 0)
	}
	if err != nil {
		in.Discard()
		return err
	}
	return in.Commit()
}

func (c *client) openUpload(folder *files.Tree, a files.Arrival) api.TransferOutcome {
	tree, err := folder.Sub("")
	if err != nil {
		return outcome(err)
	}
	in, err := tree.Begin(a)
	if err != nil {
		_ = tree.Close()
		return outcome(err)
	}
	one := &upload{in: in, tree: tree}
	id, err := c.uploads.add(one)
	if err != nil {
		one.discard()
		return api.TransferOutcome{Status: api.TransferFailed, Reason: err.Error()}
	}
	return api.TransferOutcome{Status: api.TransferOpen, Upload: id}
}

func outcome(err error) api.TransferOutcome {
	switch {
	case err == nil || errors.Is(err, files.ErrPresent):
		return api.TransferOutcome{Status: api.TransferDone}
	case errors.Is(err, files.ErrExists):
		return api.TransferOutcome{Status: api.TransferExists, Reason: transferReason(err)}
	}
	return api.TransferOutcome{Status: api.TransferFailed, Reason: transferReason(err)}
}

// aside answers from a goroutine of its own, for requests that name no root.
func (c *client) aside(fn func() (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) { return fn() })
}

func (c *client) transferPart(p api.TransferPart) (any, error) {
	if len(p.Data) > api.MaxTransferPart || len(p.Data) > 0 && p.Zeros != 0 {
		return nil, invalid("a part has at most %d bytes, or only a number of zeros", api.MaxTransferPart)
	}
	return c.aside(func() (any, error) {
		one, err := c.uploads.find(p.Upload, false)
		if err != nil {
			return nil, err
		}
		if p.Zeros != 0 {
			err = one.in.Zeros(p.Zeros, p.Offset)
		} else {
			err = one.in.Write(p.Data, p.Offset)
		}
		if err != nil {
			one.in.Discard() // it stays known until its end, for parts that are on their way
		}
		return outcome(err), nil
	})
}

func (c *client) transferEnd(p api.TransferEnd) (any, error) {
	return c.aside(func() (any, error) {
		one, err := c.uploads.find(p.Upload, true)
		if err != nil {
			return nil, err
		}
		defer func() { _ = one.tree.Close() }()
		if p.Discard {
			one.in.Discard()
			return outcome(nil), nil
		}
		return outcome(one.in.Commit()), nil
	})
}
