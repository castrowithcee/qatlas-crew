package files

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys/archivefs"
)

// open finds the entries and the folder they go to, with the rights of this process or with those of more.
func (t *Transfer) open(ctx context.Context, more *Elevated) (err error) {
	var trees []*Tree
	t.close = func() {
		for _, tree := range trees {
			_ = tree.Close()
		}
	}
	defer func() {
		if err != nil {
			t.close()
		}
	}()
	enter := func(dir string) (reach, error) {
		if more != nil {
			return more.Access(ctx, dir, false)
		}
		tree, err := Open(dir)
		if err != nil {
			return nil, err
		}
		trees = append(trees, tree)
		return tree.Access(ctx, false)
	}
	t.packed = nil // it reads through the source of before
	if t.source, err = enter(t.order.From); err != nil {
		return err
	}
	if t.target = t.source; t.order.To != t.order.From {
		if t.target, err = enter(t.order.To); err != nil {
			return err
		}
	}
	if t.into, err = t.target.folder(t.order.Into); err != nil {
		if errors.Is(err, ErrOutside) { // which Check allows, so a link leads out
			err = errLinked
		}
		return err
	}
	if t.items == nil || more != nil {
		t.find()
		t.limit(ctx)
	}
	return nil
}

// linkError says more about a link on the way.
func linkError(err error) error {
	if errors.Is(err, ErrLink) {
		return errLinked
	}
	return err
}

// find finds the entries. With more rights it finds those that it has not found without.
func (t *Transfer) find() {
	asked, names := map[string]bool{}, map[string]bool{}
	for _, name := range t.order.Asked {
		asked[name] = true
	}
	at := map[string]*transferItem{}
	var found []*transferItem
	if t.items == nil {
		for _, p := range t.order.Paths {
			t.items = append(t.items, &transferItem{path: p, apart: map[string]bool{}})
		}
	}
	for _, it := range t.items {
		if it.at != "" {
			at[it.at] = cmp.Or(at[it.at], it)
			if it.by == nil {
				names[strings.ToLower(path.Base(it.at))] = true
			}
			continue
		}
		name, err := t.locate(it)
		if it.err = linkError(err); err != nil {
			continue
		}
		found = append(found, it)
		if it.at, it.by = name, at[name]; it.by == nil {
			at[name] = it
		}
	}
	for _, it := range found {
		if it.by != nil {
			continue
		}
		for dir := path.Dir(it.at); dir != t.source.top() && dir != "/"; dir = path.Dir(dir) {
			if above := at[dir]; above != nil {
				it.by = above
			}
		}
		if it.by == nil {
			name := path.Base(it.at)
			it.first, it.asked = !names[strings.ToLower(name)], asked[name]
			names[strings.ToLower(name)] = true
		}
	}
}

// locate is the path for the kit of the entry it, which may lie in an archive. Nothing moves out of one.
func (t *Transfer) locate(it *transferItem) (string, error) {
	archive, inner, ok := splitArchive(it.path, false, func(prefix string) (fs.FileMode, error) {
		info, err := t.source.Stat(context.Background(), path.Join(t.source.top(), prefix))
		return info.Mode, err
	})
	switch {
	case !ok:
		return t.source.Path(it.path)
	case t.order.Move:
		return "", ErrInArchive
	}
	at, err := t.source.Path(archive)
	it.packed = err == nil
	return path.Join(at, inner), err
}

// limit leaves out what would be copied out of archives if it is more than can be at once.
func (t *Transfer) limit(ctx context.Context) {
	var count TransferCount
	within := true
	for _, it := range t.items {
		if it.packed && it.by == nil && within {
			way, err := t.unpacked(it)
			within = err != nil || count.size(ctx, way, it.at)
		}
	}
	for _, it := range t.items {
		if it.packed && !within {
			it.err = ErrArchiveTooLarge
		}
	}
}

// unpacked is the way to copy the entry it out of its archive.
func (t *Transfer) unpacked(it *transferItem) (unpacked, error) {
	var err error
	if t.packed == nil {
		t.packed, err = archivefs.New(&intoArchives{t.source}, archivefs.Options{})
	}
	return unpacked{FS: t.packed, base: path.Dir(it.at)}, err
}
