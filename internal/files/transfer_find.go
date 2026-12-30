package files

import (
	"cmp"
	"context"
	"path"
	"strings"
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
	if t.source, err = enter(t.order.From); err != nil {
		return err
	}
	if t.target = t.source; t.order.To != t.order.From {
		if t.target, err = enter(t.order.To); err != nil {
			return err
		}
	}
	if t.into, err = t.target.folder(t.order.Into); err != nil {
		return err
	}
	if t.items == nil || more != nil {
		t.find()
	}
	return nil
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
		name, err := t.source.Path(it.path)
		if it.err = err; err != nil {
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
