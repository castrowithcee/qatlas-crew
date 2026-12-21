package pty

import "testing"

func TestWindowsName(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Program Files\PowerShell\7\pwsh.exe`: "pwsh",
		"CMD.EXE":                                "CMD",
		"cmd":                                    "cmd",
		"tool.exe.exe":                           "tool.exe",
		".exe":                                   ".exe",
		"C:/x/node.Exe":                          "node",
		`C:\x\setup.exec`:                        "setup.exec",
	} {
		if got := windowsName(in); got != want {
			t.Errorf("windowsName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWindowsForeground(t *testing.T) {
	kids := []winChild{{pid: 11, created: 5}, {pid: 12, created: 9}, {pid: 13, created: 7}}
	for _, c := range []struct {
		name     string
		children []winChild
		want     uint32
	}{
		{"pwsh", kids, 12},
		{"PowerShell", kids, 12},
		{"Cmd", kids, 12},
		{"pwsh", nil, 1},
		{"pwsh", []winChild{{pid: 11}}, 11}, // creation time unknown
		{"claude", kids, 1},                 // helpers of a program are not in front of it
		{"node", nil, 1},
	} {
		if got := windowsForeground(1, c.name, c.children); got != c.want {
			t.Errorf("%s with %v: got %d, want %d", c.name, c.children, got, c.want)
		}
	}
}
