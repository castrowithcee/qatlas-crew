package config

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// DefaultDocument is a settings file with every default. The key bindings are
// comments, so that a copy of it does not pin them.
func DefaultDocument() ([]byte, error) {
	cfg := Default()
	_, encode, _ := codec("")
	data, err := encode(cfg)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.Write(data)
	b.WriteString("\n# Keys, \"prefix+\" means as the first key in the list of actions, which the prefix opens.\n# keys:\n")
	fmt.Fprintf(&b, "#   prefix: %q\n", DefaultPrefix)
	for _, a := range Actions {
		value, err := yaml.Marshal(&yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: scalars(a.Defaults)})
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "#   %s: %s", a.Name, value)
	}
	return []byte(b.String()), nil
}

func scalars(values []string) []*yaml.Node {
	out := make([]*yaml.Node, len(values))
	for i, v := range values {
		out[i] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v, Style: yaml.DoubleQuotedStyle}
	}
	return out
}
