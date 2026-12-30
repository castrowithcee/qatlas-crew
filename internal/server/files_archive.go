package server

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
)

const (
	// maxLeftListed bounds how many entries of each list an answer holds, well below proto.MaxFrame.
	maxLeftListed = 100
	// maxNumber is how far a taken name is numbered.
	maxNumber = 1000
	// tempPrefix begins the folder in which something is made before it gets its name.
	tempPrefix = ".qcrew-archive-"
)

func init() {
	methods[api.MethodFilesPack] = handle((*client).filesPack)
	methods[api.MethodFilesUnpack] = handle((*client).filesUnpack)
	methods[api.MethodFilesPackDownload] = handle((*client).filesPackDownload)
}

// openLocal opens the folder dir below root, which has to stay below it, as for the other file methods.
func (s *Server) openLocal(root, dir string) (*archive.Local, error) {
	tree, err := files.Open(root)
	if err != nil {
		return nil, fileError(err)
	}
	defer func() { _ = tree.Close() }()
	if dir != "" {
		sub, err := tree.Sub(dir)
		if err != nil {
			return nil, fileError(err)
		}
		_ = sub.Close()
	}
	local, err := archive.OpenLocal(filepath.Join(root, filepath.FromSlash(dir)), archive.LocalOptions{TempPrefix: tempPrefix})
	if err != nil {
		return nil, fileError(err)
	}
	return local, nil
}

func (s *Server) target(t archive.Target) archive.Target {
	if s.opts.WrapTarget != nil {
		return s.opts.WrapTarget(t)
	}
	return t
}

// packRequest checks what files.pack and files.pack.download ask for, and returns the stem of the archive.
func packRequest(p api.FilesPack) (stem string, err error) {
	if len(p.Names) == 0 || len(p.Names) > api.MaxTransferEntries {
		return "", invalid("between 1 and %d names", api.MaxTransferEntries)
	}
	for _, name := range p.Names {
		if _, err := files.Check(name); err != nil || name == "" || strings.Contains(name, "/") {
			return "", invalid("not the name of an entry of the folder")
		}
	}
	ending := "." + p.Format
	stem = p.Name
	if len(stem) >= len(ending) && strings.EqualFold(stem[len(stem)-len(ending):], ending) {
		stem = stem[:len(stem)-len(ending)]
	}
	if stem == "" || !files.UsableName(stem+ending) || strings.ContainsAny(stem, `/\`) {
		return "", invalid("%v", files.ErrName)
	}
	return stem, nil
}

func (c *client) filesPack(p api.FilesPack) (any, error) {
	if p.Format != api.ArchiveZip && p.Format != api.ArchiveTarGz {
		return nil, invalid("the format is zip or tar.gz")
	}
	stem, err := packRequest(p)
	if err != nil {
		return nil, err
	}
	return c.atRoot(p.FilesAt, func(root string) (any, error) {
		if err := files.Writable(root, []string{p.Path}); err != nil {
			return nil, err
		}
		local, err := c.s.openLocal(root, p.Path)
		if err != nil {
			return nil, err
		}
		id, err := c.s.startJob(&fileJob{run: func(ctx context.Context, j *fileJob) error {
			defer func() { _ = local.Close() }()
			name, err := c.s.pack(ctx, j, local, local, p, stem)
			if err == nil {
				j.made(root, path.Join(p.Path, name))
			}
			return err
		}})
		if err != nil {
			_ = local.Close()
			return nil, err
		}
		return api.FileJobStarted{Job: id}, nil
	})
}

func (c *client) filesPackDownload(p api.FilesPack) (any, error) {
	if p.Format != "" && p.Format != api.ArchiveZip {
		return nil, invalid("a download is a zip file")
	}
	p.Format = api.ArchiveZip
	stem, err := packRequest(p)
	if err != nil {
		return nil, err
	}
	return c.atRoot(p.FilesAt, func(root string) (any, error) {
		if err := files.Writable(root, []string{p.Path}); err != nil {
			return nil, err
		}
		from, err := c.s.openLocal(root, p.Path)
		if err != nil {
			return nil, err
		}
		id, err := c.s.startJob(&fileJob{owner: c, download: true, run: func(ctx context.Context, j *fileJob) error {
			defer func() { _ = from.Close() }()
			to, err := archive.OpenLocal(j.dir, archive.LocalOptions{TempPrefix: tempPrefix})
			if err != nil {
				return err
			}
			defer func() { _ = to.Close() }()
			name, err := c.s.pack(ctx, j, from, to, p, stem)
			if err == nil {
				j.made(j.dir, name)
			}
			return err
		}})
		if err != nil {
			_ = from.Close()
			return nil, err
		}
		return api.FileJobStarted{Job: id}, nil
	})
}

// pack makes the archive and returns the name it got.
func (s *Server) pack(ctx context.Context, j *fileJob, from archive.Source, to archive.Target, p api.FilesPack,
	stem string,
) (string, error) {
	ending := "." + p.Format
	numbered := &numberedTarget{Target: s.target(to), stem: stem, ending: ending}
	out, err := archive.Pack(ctx, from, p.Names, numbered, stem+ending,
		archive.PackOptions{Format: p.Format, Progress: j.progress})
	j.leftOut(out.Left, out.Unread, out.Leftover)
	return numbered.got, err
}

// numberedTarget gives an archive the first free name of "stem.ending", "stem 2.ending" and so on. It takes the name
// only when the archive is complete, so a name taken meanwhile is never replaced.
type numberedTarget struct {
	archive.Target
	stem, ending, got string
}

// Lstat says that every name is free, as Pack would otherwise give up on a taken one before it starts.
func (t *numberedTarget) Lstat(context.Context, string) (archive.Info, error) {
	return archive.Info{}, fs.ErrNotExist
}

func (t *numberedTarget) Stage(ctx context.Context) (archive.Stage, error) {
	stage, err := t.Target.Stage(ctx)
	if err != nil {
		return nil, err
	}
	return &numberedStage{Stage: stage, t: t}, nil
}

type numberedStage struct {
	archive.Stage
	t *numberedTarget
}

func (s *numberedStage) PublishFile(ctx context.Context, from, _ string) error {
	err := fs.ErrExist
	for n := 1; n <= maxNumber && errors.Is(err, fs.ErrExist); n++ {
		name := numberedName(s.t.stem, s.t.ending, n)
		if err = s.Stage.PublishFile(ctx, from, name); err == nil {
			s.t.got = name
		}
	}
	return err
}

func numberedName(stem, ending string, n int) string {
	if n == 1 {
		return stem + ending
	}
	return stem + " " + strconv.Itoa(n) + ending
}

func (c *client) filesUnpack(p api.FilesAt) (any, error) {
	if _, err := files.Check(p.Path); err != nil || p.Path == "" {
		return nil, invalid("not the path of an archive")
	}
	return c.atRoot(p, func(root string) (any, error) {
		if err := files.Writable(root, nil, p.Path); err != nil {
			return nil, err
		}
		dir, name := path.Split(p.Path)
		dir = strings.TrimSuffix(dir, "/")
		local, err := c.s.openLocal(root, dir)
		if err != nil {
			return nil, err
		}
		file, err := local.Open(context.Background(), name)
		if err != nil {
			_ = local.Close()
			if errors.Is(err, errors.ErrUnsupported) {
				err = files.ErrKind
			}
			return nil, fileError(err)
		}
		done := func() { _ = file.Close(); _ = local.Close() }
		id, err := c.s.startJob(&fileJob{run: func(ctx context.Context, j *fileJob) error {
			defer done()
			made, err := c.s.unpack(ctx, j, file, local, name)
			if err == nil {
				j.made(root, path.Join(dir, made))
			}
			return err
		}})
		if err != nil {
			done()
			return nil, err
		}
		return api.FileJobStarted{Job: id}, nil
	})
}

// unpack makes a folder of the archive beside it, named after it, and returns the name it got.
func (s *Server) unpack(ctx context.Context, j *fileJob, file archive.File, to archive.Target, name string) (string, error) {
	a, err := archive.Read(ctx, file, archive.Options{Progress: func(done, total int64) {
		j.progress(archive.Progress{Bytes: done, TotalBytes: total})
	}})
	if err != nil {
		return "", err
	}
	stem, _ := archive.Stem(name)
	out, err := a.Unpack(ctx, s.target(to), stem, archive.UnpackOptions{Progress: j.progress, Another: func(n int) string {
		if n >= maxNumber {
			return ""
		}
		return numberedName(stem, "", n+1)
	}})
	j.leftOut(out.Left, nil, out.Leftover)
	return out.Name, err
}

func (j *fileJob) progress(p archive.Progress) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Entry = clip(strings.ToValidUTF8(p.Entry, "?"), maxGitLine)
	j.state.Files, j.state.TotalFiles, j.state.Bytes, j.state.TotalBytes = p.Files, p.TotalFiles, p.Bytes, p.TotalBytes
}

func (j *fileJob) made(root, path string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Root, j.state.Path = root, path
}

func (j *fileJob) leftOut(left, unread []archive.Left, leftover error) {
	list := func(all []archive.Left) (out []api.FileLeft) {
		for _, l := range all[:min(len(all), maxLeftListed)] {
			out = append(out, fileLeft(l.Name, l.Err))
		}
		return out
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Left, j.state.LeftCount = list(left), len(left)
	j.state.Unread, j.state.UnreadCount = list(unread), len(unread)
	j.state.Leftover = leftover != nil
}

func fileLeft(name string, err error) api.FileLeft {
	return api.FileLeft{Name: clip(strings.ToValidUTF8(name, "?"), maxGitLine), Reason: jobReason(err)}
}

// jobReason says why, without what the system says, which may quote names.
func jobReason(err error) string {
	for _, known := range []error{
		archive.ErrNoArchive, archive.ErrDamaged, archive.ErrTooLarge, archive.ErrChanged, archive.ErrEncrypted,
		archive.ErrUnsafe, archive.ErrOutside, archive.ErrSpecial, archive.ErrReplaced, archive.ErrName,
		archive.ErrIncomplete, archive.ErrNothing, files.ErrName,
	} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	switch {
	case errors.Is(err, errSudoClosed):
		return err.Error()
	case errors.Is(err, context.Canceled):
		return "Cancelled."
	case files.IsNoRoom(err):
		return files.ErrNoRoom.Error()
	case errors.Is(err, fs.ErrExist):
		return "the name is taken"
	case errors.Is(err, fs.ErrInvalid):
		return files.ErrName.Error()
	case errors.Is(err, errors.ErrUnsupported):
		return "this system cannot make it"
	}
	return exchange.Reason(err)
}
