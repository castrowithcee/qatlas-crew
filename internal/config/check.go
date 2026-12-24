package config

// Unreadable is the problem of a settings file that cannot be opened at all.
const Unreadable = "The settings file cannot be read. Defaults are in use."

// Check reads the file at path anew and returns what is wrong in it, one line
// each. Nothing wrong, or no file, gives none. The lines quote the file.
func Check(path string) []string {
	_, problems, err := Open(path)
	var out []string
	if err != nil {
		out = []string{Unreadable}
	}
	for _, p := range problems {
		out = append(out, p.Error())
	}
	return out
}
