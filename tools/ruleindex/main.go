// Command ruleindex writes the index of the agent detection rules. Run it from
// the module root with "just rule-index".
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
)

func main() {
	dir := filepath.Join("internal", "agent", "manifests")
	out, err := agent.BuildIndex(os.DirFS(dir))
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, agent.IndexFile), out, 0o644)
	}
	if err != nil {
		log.Fatal(err)
	}
}
