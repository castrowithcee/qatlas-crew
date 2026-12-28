package doctor

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// The free space below which qcrew soon cannot, or may not, save its sessions.
const (
	spaceError   = 100 << 20
	spaceWarning = 1 << 30
)

func (d Deps) checkConfig() []kit.Finding {
	const subject = "config.yaml"
	path := d.Layout.ConfigFile()
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ok(subject)
	}
	var data []byte
	if err == nil && info.Mode().IsRegular() {
		data, err = os.ReadFile(path)
	}
	if err != nil || !info.Mode().IsRegular() {
		return problem(kit.SeverityError, subject, "the file cannot be read, defaults are in use",
			"Make "+clean(path)+" a file that you can read.")
	}
	_, problems := config.Parse(path, data)
	if len(problems) == 0 {
		return ok(subject)
	}
	// The messages can quote values, so only the lines are named.
	var lines []string
	for _, p := range problems {
		if line := strconv.Itoa(p.Line); p.Line > 0 && len(lines) < 10 && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	cause := "parts of it are not valid, defaults are used for them"
	if len(lines) > 0 {
		cause += " (line " + strings.Join(lines, ", ") + ")"
	}
	return problem(kit.SeverityError, subject, cause,
		"Run 'qcrew config check', which shows each problem, and fix "+clean(path)+".")
}

func (d Deps) checkSpace() []kit.Finding {
	const subject = "free space"
	folder := d.Layout.Root
	for {
		if _, err := os.Stat(folder); !errors.Is(err, fs.ErrNotExist) || filepath.Dir(folder) == folder {
			break
		}
		folder = filepath.Dir(folder)
	}
	free, err := d.FreeSpace(folder)
	if err != nil {
		return unchecked(subject, "the system does not tell the free space",
			"Look at the free space of the disk with "+clean(d.Layout.Root)+". 1 GiB or more is fine.")
	}
	if free >= spaceWarning {
		return ok(subject)
	}
	severity := kit.SeverityWarning
	if free < spaceError {
		severity = kit.SeverityError
	}
	return problem(severity, subject, "only "+strconv.FormatUint(free>>20, 10)+" MiB are free for "+clean(d.Layout.Root),
		"Free some space on that disk.")
}
