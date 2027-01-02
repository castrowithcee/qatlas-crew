package overview

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// counterVersion says how lines are counted. Raise it with every version of the kit that counts otherwise.
	counterVersion = 2
	cacheFormat    = 1
	// maxBlob is the size above which a file does not count: hardly anybody writes it by hand.
	maxBlob = 4 << 20
	// saveEvery is how many new contents are counted between two writes, so that a killed server loses little.
	saveEvery = 5000
	// spare is how many contents beside twice those of the commit are kept, for other branches and working trees.
	spare = 1000
)

// Language is the code lines of one language.
type Language struct {
	Name  string `json:"name"`
	Lines int    `json:"lines"`
}

// Code is what the files of a commit hold. Without a commit, Commit is empty.
type Code struct {
	Commit    string     `json:"commit"`
	Lines     int        `json:"lines"`
	Languages []Language `json:"languages"` // the largest first
	// Incomplete says that the repository lacks contents, which are never fetched.
	Incomplete bool `json:"incomplete"`
}

// Counter counts the code of repositories. It keeps what it counted in one file per repository in Dir, nothing where
// Dir is empty. It is not safe for concurrent use of one repository.
type Counter struct{ Dir string }

// cache is the content of the file of a repository, which its working trees share.
type cache struct {
	Counter int             `json:"counter"`
	Blobs   map[string]int  `json:"blobs"` // lines by blob and language
	Trees   map[string]Code `json:"trees"` // the last complete result of each working tree

	path string // empty if nothing is kept
}

// Known returns the result for the commit checked out in root if it was counted already. It runs one git that reads
// HEAD and nothing else.
func (c Counter) Known(ctx context.Context, root string) (Code, bool, error) {
	head, err := headCommit(ctx, githost.Local, root)
	if err != nil || head == "" {
		return Code{}, err == nil, err
	}
	code, ok := c.load(root).Trees[root]
	return code, ok && code.Commit == head, nil
}

// Count counts the commit checked out in root, reading only the contents it has not counted before. It works on one
// goroutine of low priority. What is counted when ctx ends is kept.
func (c Counter) Count(ctx context.Context, root string) (Code, error) {
	var code Code
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		idle()
		code, err = c.count(ctx, root)
	}()
	<-done
	return code, err
}

func (c Counter) count(ctx context.Context, root string) (Code, error) {
	head, err := headCommit(ctx, githost.Local, root)
	if err != nil || head == "" {
		return Code{}, err
	}
	kept := c.load(root)
	if code, ok := kept.Trees[root]; ok && code.Commit == head {
		return code, nil
	}
	files, err := commitFiles(ctx, githost.Background, root, head)
	if err != nil {
		var refused *git.Error
		if errors.As(err, &refused) && partial(ctx, githost.Local, root) { // a clone without trees
			return Code{Commit: head, Incomplete: true}, nil
		}
		return Code{}, err
	}
	w := kept.want(files)
	if err := kept.fill(ctx, root, w); err != nil {
		kept.save()
		return Code{}, err
	}
	code := kept.sum(head, w)
	kept.prune(w.uses)
	delete(kept.Trees, root)
	if !code.Incomplete {
		kept.Trees[root] = code
	}
	kept.save()
	return code, nil
}

// wanted is what the files of a commit ask of the cache.
type wanted struct {
	uses      map[string]int      // how often each key is in the commit
	languages map[string]string   // of each key
	need      map[string][]string // the keys of each content that is still to be counted
	paths     map[string]string   // one of each key of need
	ids       []string            // of need, in the order of the files
}

func (k *cache) want(files []commitFile) wanted {
	w := wanted{uses: map[string]int{}, languages: map[string]string{}, need: map[string][]string{}, paths: map[string]string{}}
	known := map[string]string{} // the kit takes too long to be asked about each file
	for _, f := range files {
		kind := kindOf(f.Path)
		language, ok := known[kind]
		if !ok {
			language = languageOf(kind)
			known[kind] = language
		}
		if language == "" {
			continue
		}
		// One content has a count of its own for each language its names give it.
		key := f.ID + " " + language
		w.uses[key]++
		w.languages[key] = language
		if _, ok := k.Blobs[key]; ok || w.uses[key] > 1 {
			continue
		}
		if w.need[f.ID] == nil {
			w.ids = append(w.ids, f.ID)
		}
		w.need[f.ID] = append(w.need[f.ID], key)
		w.paths[key] = f.Path
	}
	return w
}

// fill counts the contents that are still wanted.
func (k *cache) fill(ctx context.Context, root string, w wanted) error {
	n := 0
	return blobs(ctx, githost.Background, root, w.ids, maxBlob, func(id string, data []byte) {
		for _, key := range w.need[id] {
			k.Blobs[key] = countCode(w.paths[key], data)
		}
		if n++; n%saveEvery == 0 {
			k.save()
		}
	})
}

// sum adds up the lines of the keys of a commit. A key without a count lacks its content.
func (k *cache) sum(head string, w wanted) Code {
	code := Code{Commit: head}
	lines := map[string]int{}
	for key, times := range w.uses {
		n, ok := k.Blobs[key]
		if !ok {
			code.Incomplete = true
			continue
		}
		lines[w.languages[key]] += n * times
		code.Lines += n * times
	}
	for name, n := range lines {
		if n > 0 {
			code.Languages = append(code.Languages, Language{name, n})
		}
	}
	slices.SortFunc(code.Languages, func(a, b Language) int {
		return cmp.Or(cmp.Compare(b.Lines, a.Lines), cmp.Compare(a.Name, b.Name))
	})
	return code
}

// prune forgets the contents the commit does not have once they are too many, and working trees that are gone.
func (k *cache) prune(uses map[string]int) {
	if len(k.Blobs) > 2*len(uses)+spare {
		maps.DeleteFunc(k.Blobs, func(key string, _ int) bool { return uses[key] == 0 })
	}
	maps.DeleteFunc(k.Trees, func(root string, _ Code) bool {
		_, err := os.Stat(root)
		return errors.Is(err, os.ErrNotExist)
	})
}

// load reads the file of the repository of root. A broken one and one of another counter is replaced, one of an unknown
// format is left alone and nothing is kept.
func (c Counter) load(root string) *cache {
	k := &cache{}
	if common := commonDir(root); c.Dir != "" && common != "" {
		if real, err := filepath.EvalSymlinks(common); err == nil {
			common = real
		}
		sum := sha256.Sum256([]byte(common))
		k.path = filepath.Join(c.Dir, hex.EncodeToString(sum[:16])+".json")
		var format *store.FormatError
		err := store.ReadState(k.path, cacheFormat, k)
		if errors.As(err, &format) {
			k.path = ""
		}
		if err != nil || k.Counter != counterVersion {
			k.Blobs, k.Trees = nil, nil
		}
	}
	k.Counter = counterVersion
	if k.Blobs == nil {
		k.Blobs = map[string]int{}
	}
	if k.Trees == nil {
		k.Trees = map[string]Code{}
	}
	return k
}

// save writes the file. That it cannot be written costs only the time to count again.
func (k *cache) save() {
	if k.path == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(k.path), 0o700) == nil {
		_ = store.WriteState(k.path, cacheFormat, k)
	}
}
