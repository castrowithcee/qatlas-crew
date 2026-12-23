package clienttest

import "slices"

// Methods returns the methods of requests.
func Methods(requests []Request) []string {
	var out []string
	for _, r := range requests {
		out = append(out, r.Method)
	}
	return slices.Clip(out)
}
