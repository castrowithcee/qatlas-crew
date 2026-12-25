package files

import (
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestElevatedKeepsAttributesOrRefuses(t *testing.T) {
	e, _ := service(t)
	dir := served(t)
	if err := unix.Setxattr(filepath.Join(dir, "link"), "user.note", []byte("x"), 0); err != nil {
		t.Skip("no attributes here: ", err)
	}
	c, err := e.Read(dir, "link")
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.Save(dir, "link", Edit{Text: "new", Encoding: c.Encoding, Revision: c.Revision})
	if !errors.Is(err, ErrRights) {
		t.Errorf("got %v, want %v", err, ErrRights)
	}
}
