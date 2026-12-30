package compare

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// maxFolder bounds what a server can make this client keep of one folder.
const maxFolder = 200_000

var (
	errAnswer     = errors.New("the server there gave an answer that makes no sense")
	errIncomplete = errors.New("the folder holds too many entries")
	errRefused    = errors.New("the server there cannot read the file or folder")
)

// host is a Side that can be compared, as those of package transfer are.
type host interface {
	transfer.Side
	Folder(context.Context, api.FilesList) (api.FileList, error)
	Sum(context.Context, api.FilesSum) (api.FileSums, error)
	Readable(context.Context, api.FilesSum) (api.FileSums, error)
}

// view is one side as a read-only fsys.FS. Its "/" is the compared folder, so no path of the machine shows, however
// that writes them. With file set it holds only that file, under the name alias.
type view struct {
	host host
	// at is the root that is asked with; its Path is not used.
	at api.FilesAt
	// base is the compared folder below the root, and file the compared file.
	base, file, alias string
}

var (
	_ fsys.FS     = (*view)(nil)
	_ fsys.Summer = (*view)(nil)
)

// rel is the path below the root that name means.
func (v *view) rel(name string) (string, error) {
	below := strings.TrimPrefix(name, "/")
	switch {
	case v.file == "":
		return path.Join(v.base, below), nil
	case below == v.alias:
		return v.file, nil
	}
	return "", &fsys.Error{Op: fsys.OpLstat, Path: name, Kind: fsys.ErrNotExist}
}

// failed is err as a fsys.Error.
func failed(op fsys.Op, name string, err error) error {
	out := &fsys.Error{Op: op, Path: name, Err: err}
	var peer *proto.Error
	switch {
	case errors.Is(err, transfer.ErrLost):
		out.Kind = fsys.ErrDisconnected
	case errors.As(err, &peer) && peer.Code == api.CodeNotFound:
		out.Kind = fsys.ErrNotExist
	}
	return out
}

// refused is what a server says about one entry. The text itself is untrusted and left out.
func refused(op fsys.Op, name, reason string) error {
	out := &fsys.Error{Op: op, Path: name}
	switch reason {
	case exchange.Reason(fs.ErrNotExist):
		out.Kind = fsys.ErrNotExist
	case exchange.Reason(fs.ErrPermission):
		out.Kind = fsys.ErrPermission
	case files.ErrChanged.Error():
		out.Kind = fsys.ErrChanged
	default:
		out.Err = errRefused
	}
	return out
}

// info describes an entry. Times count in milliseconds, which is what a listing has and both kinds of systems keep.
func (v *view) info(name, kind string, size, millis int64, target string) fsys.Info {
	i := fsys.Info{Name: name, Mode: fs.ModeIrregular, UID: -1, GID: -1}
	if millis != 0 {
		i.ModTime = time.UnixMilli(millis)
	}
	switch kind {
	case api.FileKindFile:
		i.Mode, i.Size = 0o444, max(size, 0)
	case api.FileKindDir:
		i.Mode = fs.ModeDir | 0o555
	case api.FileKindLink:
		i.Mode = fs.ModeSymlink
		if !strings.HasPrefix(v.at.Root, "/") { // Windows
			target = strings.ReplaceAll(target, `\`, "/")
		}
		// A target that is not valid text is asked for again, which says so.
		if !strings.ContainsRune(target, '\uFFFD') {
			i.Link = target
		}
	}
	return i
}

// entry asks for the file or link rel itself.
func (v *view) entry(ctx context.Context, op fsys.Op, name string) (api.TransferEntry, error) {
	rel, err := v.rel(name)
	if err != nil {
		return api.TransferEntry{}, err
	}
	out, err := v.host.List(ctx, api.TransferList{FilesAt: v.at, Paths: []string{rel}})
	switch {
	case err != nil:
		return api.TransferEntry{}, failed(op, name, err)
	case len(out.Entries) == 0 || out.Entries[0].Index != 0 || out.Entries[0].Path != "":
		return api.TransferEntry{}, failed(op, name, errAnswer)
	case out.Entries[0].Reason != "":
		return api.TransferEntry{}, refused(op, name, out.Entries[0].Reason)
	}
	return out.Entries[0], nil
}

// Lstat describes a file or link. Of folders only the top one can be asked about.
func (v *view) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	if name == "/" {
		return v.info("/", api.FileKindDir, 0, 0, ""), nil
	}
	e, err := v.entry(ctx, fsys.OpLstat, name)
	if err != nil {
		return fsys.Info{}, err
	}
	return v.info(path.Base(name), e.Kind, e.Size, e.Modified/int64(time.Millisecond), e.Target), nil
}

// Stat is Lstat: nothing here follows links.
func (v *view) Stat(ctx context.Context, name string) (fsys.Info, error) { return v.Lstat(ctx, name) }

// ReadLink returns where a link points.
func (v *view) ReadLink(ctx context.Context, name string) (string, error) {
	e, err := v.entry(ctx, fsys.OpReadLink, name)
	if err == nil && (e.Kind != api.FileKindLink || e.Target == "") {
		err = &fsys.Error{Op: fsys.OpReadLink, Path: name, Kind: fsys.ErrChanged}
	}
	return e.Target, err
}

// listing is a folder that has been read as a whole.
type listing struct{ entries []fsys.Info }

func (l *listing) Next(context.Context) ([]fsys.Info, error) {
	out := l.entries
	l.entries = nil
	if len(out) == 0 {
		return nil, io.EOF
	}
	return out, nil
}

func (l *listing) Close() error { return nil }

// List reads a folder.
func (v *view) List(ctx context.Context, name string) (fsys.Listing, error) {
	if v.file != "" {
		info, err := v.Lstat(ctx, path.Join(name, v.alias))
		if err != nil {
			return nil, err
		}
		return &listing{[]fsys.Info{info}}, nil
	}
	rel, err := v.rel(name)
	if err != nil {
		return nil, err
	}
	at := v.at
	at.Path = rel
	out, revision := &listing{}, ""
	for offset := 0; ; {
		part, err := v.host.Folder(ctx, api.FilesList{FilesAt: at, Offset: offset})
		switch {
		case err != nil:
			return nil, failed(fsys.OpList, name, err)
		case offset > 0 && part.Revision != revision:
			return nil, &fsys.Error{Op: fsys.OpList, Path: name, Kind: fsys.ErrChanged}
		case part.Truncated || len(out.entries)+len(part.Entries) > maxFolder:
			return nil, failed(fsys.OpList, name, errIncomplete)
		}
		revision = part.Revision
		for _, e := range part.Entries {
			i := v.info(e.Name, e.Kind, e.Size, e.Modified, e.Target)
			i.NameOnly = e.Broken
			out.entries = append(out.entries, i)
		}
		if part.Next == 0 {
			return out, nil
		}
		if part.Next <= offset || len(part.Entries) == 0 {
			return nil, failed(fsys.OpList, name, errAnswer)
		}
		offset = part.Next
	}
}

// ask names the files to the machine that has them.
func (v *view) ask(names []string) (api.FilesSum, error) {
	out := api.FilesSum{FilesAt: v.at, Paths: make([]string, len(names))}
	for i, name := range names {
		rel, err := v.rel(name)
		if err != nil {
			return out, err
		}
		out.Paths[i] = rel
	}
	return out, nil
}

// readable asks the machine of the files which of them it can read, and gives an error for each that it cannot.
func (v *view) readable(ctx context.Context, names []string) ([]error, error) {
	ask, err := v.ask(names)
	if err != nil {
		return nil, err
	}
	got, err := v.host.Readable(ctx, ask)
	if err == nil && len(got.Sums) != len(names) {
		err = errAnswer
	}
	if err != nil {
		return nil, failed(fsys.OpOpen, names[0], err)
	}
	out := make([]error, len(names))
	for i, s := range got.Sums {
		if s.Reason != "" {
			out[i] = refused(fsys.OpOpen, names[i], s.Reason)
		}
	}
	return out, nil
}

// Sums has the machine of the files compute their checksums.
func (v *view) Sums(ctx context.Context, names []string) ([]fsys.Sum, error) {
	ask, err := v.ask(names)
	if err != nil {
		return nil, err
	}
	got, err := v.host.Sum(ctx, ask)
	if err == nil && len(got.Sums) != len(names) {
		err = errAnswer
	}
	if err != nil {
		return nil, failed(fsys.OpRead, names[0], err)
	}
	out := make([]fsys.Sum, len(names))
	for i, s := range got.Sums {
		out[i] = fsys.Sum{Path: names[i], SHA256: s.Sum}
		if s.Reason != "" {
			out[i].Err = refused(fsys.OpRead, names[i], s.Reason)
		}
	}
	return out, nil
}

// Open reads the content of a file, which only a diff needs: checksums come from Sums.
func (v *view) Open(ctx context.Context, name string) (fsys.File, error) {
	e, err := v.entry(ctx, fsys.OpOpen, name)
	if err != nil {
		return nil, err
	}
	if e.Kind != api.FileKindFile {
		return nil, &fsys.Error{Op: fsys.OpOpen, Path: name, Kind: fsys.ErrUnsupported}
	}
	rel, err := v.rel(name)
	if err != nil {
		return nil, err
	}
	info := v.info(path.Base(name), e.Kind, e.Size, e.Modified/int64(time.Millisecond), "")
	return &file{view: v, name: name, rel: rel, revision: e.Revision, info: info}, nil
}

type file struct {
	view                *view
	name, rel, revision string
	info                fsys.Info
}

func (f *file) Stat(context.Context) (fsys.Info, error) { return f.info, nil }

func (f *file) Close() error { return nil }

func (f *file) ReadAt(ctx context.Context, p []byte, off int64) (n int, err error) {
	for n < len(p) && off+int64(n) < f.info.Size {
		size := int(min(int64(len(p)-n), api.MaxTransferPart, f.info.Size-off-int64(n)))
		part, err := f.part(ctx, off+int64(n), size)
		if err != nil {
			return n, err
		}
		n += copy(p[n:], part)
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (f *file) part(ctx context.Context, offset int64, size int) ([]byte, error) {
	out, err := f.view.host.Read(ctx, api.TransferRead{FilesAt: f.view.at,
		Parts: []api.TransferWanted{{Path: f.rel, Revision: f.revision, Offset: offset, Size: size}}})
	switch {
	case err != nil:
		return nil, failed(fsys.OpRead, f.name, err)
	case len(out.Parts) != 1:
		return nil, failed(fsys.OpRead, f.name, errAnswer)
	}
	p := out.Parts[0]
	switch {
	case p.Status != api.TransferDone:
		return nil, refused(fsys.OpRead, f.name, cmp.Or(p.Reason, files.ErrChanged.Error()))
	case p.Zeros && len(p.Data) == 0:
		return make([]byte, size), nil
	case !p.Zeros && len(p.Data) == size:
		return p.Data, nil
	}
	return nil, failed(fsys.OpRead, f.name, errAnswer)
}
