// Package exchange copies files between this machine and another one: it answers the requests of internal/api for that
// from the files here. A server does so for its clients, and a client for the machine it runs on itself.
package exchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys/winacl"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// maxAnswer bounds what one list holds as JSON, well below proto.MaxFrame.
const maxAnswer = 3 << 19

// Files answers the requests of one connection, or of one transfer. Its methods may be called from several
// goroutines. An error means that the request as a whole failed.
type Files struct {
	// Open opens the root that a request names, and says which one it is.
	Open func(at api.FilesAt) (tree *files.Tree, root string, err error)

	uploads
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", state.ErrInvalid, fmt.Sprintf(format, a...))
}

// Refused says why a file or folder cannot be read, without what the system says, which may quote names.
func Refused(err error) error {
	for _, known := range files.ArchiveErrors {
		if errors.Is(err, known) {
			return known
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: no such file or folder", state.ErrNotFound)
	case errors.Is(err, files.ErrLink):
		return invalid("%s", Reason(err))
	case errors.Is(err, files.ErrOutside):
		return invalid("%v", files.ErrOutside)
	case errors.Is(err, files.ErrKind):
		return invalid("%v", files.ErrKind)
	}
	return invalid("cannot read the file or folder")
}

// Reason says why an entry cannot be copied, without what the system says, which may quote names.
func Reason(err error) string {
	for _, known := range slices.Concat(files.ArchiveErrors, []error{
		files.ErrReadOnly, files.ErrRights, files.ErrHardLinked, files.ErrExists, files.ErrName, files.ErrOutside,
		files.ErrRoot, files.ErrChanged, files.ErrSpecial, files.ErrOtherKind, files.ErrNoRoom, files.ErrLargeFile, files.ErrStalled,
		files.ErrIncomplete, files.ErrMeanwhile, files.ErrUnfit, files.ErrLeft, files.ErrAside,
		files.ErrStale, files.ErrNoCopy, files.ErrNotEmpty, files.ErrIntoItself, files.ErrSameFile, files.ErrLink, files.ErrSpecialBits, files.ErrShared,
		files.ErrSince, files.ErrNoAccessList, files.ErrOtherRights, winacl.ErrTooLong, winacl.ErrDamaged,
	}) {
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

// List finds what there is to copy, in parts.
func (f *Files) List(ctx context.Context, p api.TransferList) (out api.TransferListed, err error) {
	if len(p.Paths) == 0 || len(p.Paths) > api.MaxTransferEntries {
		return out, invalid("between 1 and %d paths", api.MaxTransferEntries)
	}
	from, err := parseCursor(p.Cursor, len(p.Paths))
	if err != nil {
		return out, err
	}
	tree, root, err := f.Open(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = tree.Close() }()
	out = api.TransferListed{Root: root, Entries: []api.TransferEntry{}}
	size := 0
	next, err := tree.Walk(ctx, p.Paths, from, func(e files.Walked) bool {
		wire := api.TransferEntry{
			Index: e.Index, Path: e.Path, Kind: string(e.Kind), Size: e.Size, Revision: e.Revision,
			Modified: nanos(e.Modified), Mode: uint32(e.Mode), Target: e.Target,
		}
		if e.Problem != nil {
			wire.Reason = Reason(e.Problem)
		}
		b, _ := json.Marshal(wire)
		if size += len(b) + 1; size > maxAnswer && len(out.Entries) > 0 {
			return false
		}
		out.Entries = append(out.Entries, wire)
		return true
	})
	if err != nil {
		return out, err // only the end of ctx stops a walk
	}
	if next != nil {
		out.Cursor = []byte(strconv.Itoa(next.Index) + ":" + next.Path)
	}
	return out, nil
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

// Read reads parts of files.
func (f *Files) Read(_ context.Context, p api.TransferRead) (out api.TransferContents, err error) {
	total := 0
	for _, w := range p.Parts {
		if w.Size < 0 || w.Size > api.MaxTransferPart {
			return out, invalid("a part has at most %d bytes", api.MaxTransferPart)
		}
		total += w.Size
	}
	if total > api.MaxTransferPart || len(p.Parts) > api.MaxTransferEntries {
		return out, invalid("one request reads at most %d bytes of %d files", api.MaxTransferPart, api.MaxTransferEntries)
	}
	tree, _, err := f.Open(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = tree.Close() }()
	out.Parts = make([]api.TransferData, len(p.Parts))
	for i, w := range p.Parts {
		data, err := tree.ReadPart(w.Path, w.Revision, w.Offset, w.Size)
		switch {
		case errors.Is(err, files.ErrChanged):
			out.Parts[i] = api.TransferData{Status: api.TransferChanged, Reason: Reason(err)}
		case err != nil:
			out.Parts[i] = api.TransferData{Status: api.TransferFailed, Reason: Reason(err)}
		case len(data) > 0 && allZero(data):
			out.Parts[i] = api.TransferData{Status: api.TransferDone, Zeros: true}
		default:
			out.Parts[i] = api.TransferData{Status: api.TransferDone, Data: data}
		}
	}
	return out, nil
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

// folder opens the folder of a request as a tree of its own, so nothing that is done there leaves it.
func (f *Files) folder(at api.FilesAt) (folder *files.Tree, root string, err error) {
	tree, root, err := f.Open(at)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tree.Close() }()
	if tree.InArchive(at.Path, true) {
		return nil, "", files.ErrInArchive
	}
	if folder, err = tree.Sub(at.Path); err != nil {
		return nil, "", Refused(err)
	}
	return folder, root, nil
}

// Check finds which names are taken in a folder, and free ones for them.
func (f *Files) Check(_ context.Context, p api.TransferCheck) (out api.TransferNames, err error) {
	if len(p.Names) > api.MaxTransferEntries {
		return out, invalid("at most %d names", api.MaxTransferEntries)
	}
	folder, root, err := f.folder(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = folder.Close() }()
	out = api.TransferNames{Root: root, Names: make([]api.TransferName, len(p.Names))}
	for i, n := range folder.Free(p.Names) {
		out.Names[i] = api.TransferName{Kind: string(n.Kind), Free: n.Free}
	}
	return out, nil
}

func checkPut(entries []api.TransferNew) error {
	if len(entries) > api.MaxTransferEntries {
		return invalid("at most %d entries", api.MaxTransferEntries)
	}
	total := 0
	for _, e := range entries {
		switch {
		case e.Size < 0 || len(e.Data) > 0 && int64(len(e.Data)) != e.Size:
			return invalid("the content of a file is not as long as its size")
		case e.Source != nil && (len(e.Data) > 0 || e.Zeros):
			return invalid("a file has its content or a source")
		case e.Source != nil && e.Size <= api.MaxTransferPart:
			total += int(e.Size)
		}
		total += len(e.Data)
	}
	if total > api.MaxTransferPart {
		return invalid("one request writes at most %d bytes", api.MaxTransferPart)
	}
	return nil
}

// Put makes folders, links and files. A larger file stays open for Part and End.
func (f *Files) Put(ctx context.Context, p api.TransferPut) (out api.TransferOutcomes, err error) {
	defer f.active()()
	if err := checkPut(p.Entries); err != nil {
		return out, err
	}
	folder, _, err := f.folder(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = folder.Close() }()
	tree, _, err := f.Open(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = tree.Close() }()
	out.Entries = make([]api.TransferOutcome, len(p.Entries))
	for i, e := range p.Entries {
		if err := ctx.Err(); err != nil { // nobody waits for the rest
			return out, err
		}
		if e.Kind == api.FileKindFile {
			f.sweep(folder, p.FilesAt, path.Dir(e.Path))
		}
		out.Entries[i] = f.outsideArchives(tree, folder, e)
	}
	return out, nil
}

// outsideArchives is put for an entry that does not lie in an archive.
func (f *Files) outsideArchives(tree, folder *files.Tree, e api.TransferNew) api.TransferOutcome {
	if folder.InArchive(e.Path, false) {
		return outcome(files.ErrInArchive)
	}
	return f.put(tree, folder, e)
}

// put makes the entry e in the folder. What it has as its source is below tree.
func (f *Files) put(tree, folder *files.Tree, e api.TransferNew) api.TransferOutcome {
	a := files.Arrival{Path: e.Path, Size: e.Size, Mode: fs.FileMode(e.Mode), Target: e.Target, Replace: e.Replace, Again: e.Again}
	if e.Modified != 0 {
		a.Modified = time.Unix(0, e.Modified)
	}
	if e.Source != nil {
		a.Original = &files.Original{Tree: tree, Path: e.Source.Path, Revision: e.Source.Revision, Former: e.Source.Former}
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
	case e.Source != nil && e.Size <= api.MaxTransferPart:
		data, err := tree.ReadPart(e.Source.Path, e.Source.Revision, 0, int(e.Size))
		if err != nil {
			return outcome(err)
		}
		e.Data = data
	case e.Size > 0 && len(e.Data) == 0 && !e.Zeros:
		return f.begin(tree, folder, a, e.Source)
	}
	return makeFile(folder, a, e.Data)
}

// makeFile makes a file whose content is there as a whole. Without data all its bytes are zero.
func makeFile(folder *files.Tree, a files.Arrival, data []byte) api.TransferOutcome {
	in, err := folder.Begin(a)
	if err != nil {
		return notBegun(folder, a, err)
	}
	if len(data) > 0 {
		err = in.Write(data, 0)
	} else if a.Size > 0 {
		err = in.Zeros(a.Size, 0)
	}
	if err != nil {
		in.Discard()
		return outcome(err)
	}
	return committed(in)
}

// notBegun is the outcome of a file that cannot be made, or that is there already.
func notBegun(folder *files.Tree, a files.Arrival, err error) api.TransferOutcome {
	o := outcome(err)
	if errors.Is(err, files.ErrPresent) {
		o.Copy = folder.NameOf(a)
	}
	return o
}

func committed(in *files.Incoming) api.TransferOutcome {
	o := outcome(in.Commit())
	if o.Status == api.TransferDone {
		o.Copy = in.Name()
	}
	return o
}

func (f *Files) begin(tree, folder *files.Tree, a files.Arrival, source *api.TransferSource) api.TransferOutcome {
	one := &upload{source: source}
	var err error
	if one.tree, err = folder.Sub(""); err == nil && source != nil {
		one.from, err = tree.Sub("")
	}
	if err == nil {
		one.in, err = one.tree.Begin(a)
	}
	if err != nil {
		one.close()
		return notBegun(folder, a, err)
	}
	id, err := f.add(one)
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
		return api.TransferOutcome{Status: api.TransferExists, Reason: Reason(err)}
	}
	return api.TransferOutcome{Status: api.TransferFailed, Reason: Reason(err)}
}

// Part writes a part of a file that Put has left open.
func (f *Files) Part(ctx context.Context, p api.TransferPart) (api.TransferOutcome, error) {
	defer f.active()()
	if len(p.Data) > api.MaxTransferPart || len(p.Data) > 0 && p.Zeros != 0 {
		return api.TransferOutcome{}, invalid("a part has at most %d bytes, or only a number of zeros", api.MaxTransferPart)
	}
	if p.Size < 0 || p.Size > api.MaxTransferOwn || p.Size > 0 && (len(p.Data) > 0 || p.Zeros != 0) {
		return api.TransferOutcome{}, invalid("a part of the source has at most %d bytes and no others", api.MaxTransferOwn)
	}
	one, err := f.find(p.Upload, false)
	if err != nil {
		return api.TransferOutcome{}, err
	}
	switch {
	case p.Size > 0:
		err = one.carry(ctx, p.Offset, p.Size)
	case p.Zeros != 0:
		err = one.in.Zeros(p.Zeros, p.Offset)
	default:
		err = one.in.Write(p.Data, p.Offset)
	}
	if err != nil {
		one.in.Discard() // it stays known until its end, for parts that are on their way
	}
	return outcome(err), nil
}

// End gives such a file its name, or gives it up.
func (f *Files) End(_ context.Context, p api.TransferEnd) (api.TransferOutcome, error) {
	defer f.active()()
	one, err := f.find(p.Upload, true)
	if err != nil {
		return api.TransferOutcome{}, err
	}
	defer one.close()
	if p.Discard {
		one.in.Discard()
		return outcome(nil), nil
	}
	return committed(one.in), nil
}
