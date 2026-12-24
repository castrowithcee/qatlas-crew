package vt

import "testing"

func TestSourcesSharedMemoryUnsupported(t *testing.T) {
	e := imageEmulator(t)
	wantReplies(t, e, kitty("a=q,i=1,f=24,s=1,v=1,t=s", []byte("name")), "\x1b_Gi=1;EINVAL: unsupported medium\x1b\\")
}
