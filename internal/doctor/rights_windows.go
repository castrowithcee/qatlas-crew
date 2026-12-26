package doctor

import kit "github.com/castrowithcee/qatlas-kit/doctor"

func (d Deps) checkRights() []kit.Finding {
	return unchecked("rights in the data folder", "on Windows the folder keeps the access rights of your user profile")
}
