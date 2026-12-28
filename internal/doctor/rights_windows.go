package doctor

import kit "github.com/castrowithcee/qatlas-kit/doctor"

func (d Deps) checkRights() []kit.Finding {
	return unchecked("rights in the data folder", "on Windows qcrew cannot tell who has access",
		"Open Properties, Security of "+clean(d.Layout.Root)+". All is well if only you, SYSTEM and Administrators are listed.")
}
