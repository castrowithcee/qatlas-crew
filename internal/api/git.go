package api

// Git is how the repository of a space stands, that of the directory of the
// first pane in its first tab. The names come from a repository and are
// untrusted.
type Git struct {
	// Branch is the branch, or the short commit if Detached.
	Branch   string `json:"branch"`
	Detached bool   `json:"detached,omitempty"`
	// Ahead and Behind count the commits only the branch or only its upstream has.
	Ahead  int `json:"ahead,omitempty"`
	Behind int `json:"behind,omitempty"`
}
