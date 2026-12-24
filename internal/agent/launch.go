// The programs of the agents follow herdr (src/detect/mod.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package agent

import "slices"

// Kinds lists the ids of the agents that can be started, sorted.
func (c *Catalog) Kinds() []string {
	out := append(c.IDs(), "omp", "mastracode")
	slices.Sort(out)
	return out
}

// Program returns the id of the agent that name stands for and the program that
// starts it on a system, both empty for an unknown one.
func (c *Catalog) Program(name, goos string) (id, program string) {
	switch id = c.byName(name); {
	case id == "cursor" && goos == "windows":
		return id, "cursor-agent.cmd"
	case id == "cursor":
		return id, "cursor-agent"
	case id == "kiro":
		return id, "kiro-cli"
	}
	return id, id
}
