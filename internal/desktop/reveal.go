package desktop

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Reveal shows an entry of the folder dir in the file manager: the first of names that is there.
func Reveal(dir string, names []string) error {
	path, err := first(dir, names)
	if err != nil {
		return err
	}
	return reveal(path)
}

func first(dir string, names []string) (string, error) {
	err := os.ErrNotExist
	for _, name := range names {
		if filepath.Base(name) != name || !filepath.IsLocal(name) { // it may come from another machine
			continue
		}
		path := filepath.Join(dir, name)
		if _, err = os.Lstat(path); err == nil {
			return path, nil
		}
	}
	return "", err
}

// showItems asks the file manager of a Linux desktop to select a file. dbus-send splits an array at commas, which a URI
// may write in another way.
func showItems(path string) []string {
	uri := strings.ReplaceAll((&url.URL{Scheme: "file", Path: path}).String(), ",", "%2C")
	return []string{"dbus-send", "--session", "--print-reply", "--reply-timeout=3000", "--dest=org.freedesktop.FileManager1",
		"/org/freedesktop/FileManager1", "org.freedesktop.FileManager1.ShowItems", "array:string:" + uri, "string:"}
}

// explorerLine is the command line that has Explorer select a file. Explorer reads it in its own way, in which only
// quotes around the path keep its commas and blanks. A quote cannot be in a name on Windows.
func explorerLine(path string) (line string, ok bool) {
	return `explorer.exe /select,"` + path + `"`, !strings.ContainsAny(path, "\"\x00")
}
