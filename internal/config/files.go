package config

import "go.yaml.in/yaml/v3"

// FileSwitches say which entries Files shows of a folder.
type FileSwitches struct {
	ShowHidden bool `yaml:"files_show_hidden"`
	// ShowGit shows .git, which stays away otherwise, also with ShowHidden.
	ShowGit bool `yaml:"files_show_git"`
}

// set takes one switch of Files, unknownSetting for any other.
func (f *FileSwitches) set(name string, v *yaml.Node) string {
	switch name {
	case "files_show_hidden":
		return setSwitch(name, v, &f.ShowHidden)
	case "files_show_git":
		return setSwitch(name, v, &f.ShowGit)
	}
	return unknownSetting
}
