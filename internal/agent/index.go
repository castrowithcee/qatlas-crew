package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// IndexFile lists the rule files of a folder for Update. "just rule-index"
// writes it.
const IndexFile = "index.json"

const indexFormat = 1

// index is the content of IndexFile. The file of an agent is <agent>.toml.
type index struct {
	Format int         `json:"format"`
	Rules  []indexRule `json:"rules"`
}

type indexRule struct {
	Agent   string `json:"agent"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// BuildIndex returns the index of the rule files in dir.
func BuildIndex(dir fs.FS) ([]byte, error) {
	files, err := fs.Glob(dir, "*.toml")
	if err != nil {
		return nil, err
	}
	x := index{Format: indexFormat}
	for _, name := range files {
		data, err := fs.ReadFile(dir, name)
		if err != nil {
			return nil, err
		}
		l, err := load(string(data), Source{})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		m := l.Manifest
		if m.ID+".toml" != name || m.Version == nil || len(data) > maxFileBytes {
			return nil, fmt.Errorf("%s: needs the id of its name, a version and at most %d bytes", name, maxFileBytes)
		}
		x.Rules = append(x.Rules, indexRule{m.ID, strings.TrimSpace(*m.Version), checksum(data)})
	}
	out, err := json.MarshalIndent(x, "", "  ")
	return append(out, '\n'), err
}
