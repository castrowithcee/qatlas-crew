package ui

import (
	"testing"
	"unsafe"
)

// The cases follow herdr (src/platform/windows.rs, Apache-2.0).
func TestToggleKeyAndTap(t *testing.T) {
	if vk, ok := toggleKey(0x0412); !ok || vk != vkHangul {
		t.Errorf("Korean: %#x %t", vk, ok)
	}
	for _, lang := range []uint16{0x0409, 0x0411, 0x0804} {
		if _, ok := toggleKey(lang); ok {
			t.Errorf("%#x has a key", lang)
		}
	}
	if size := unsafe.Sizeof(keyInput{}); size != 40 {
		t.Errorf("an input has %d bytes", size)
	}
	for queued, want := range map[int]bool{2: true, 1: true, 0: false} {
		var sent []int
		got := tapKey(vkHangul, func(in []keyInput) int {
			sent = append(sent, len(in))
			return queued
		})
		if got != want || queued == 1 && len(sent) != 2 {
			t.Errorf("%d queued: %t after %v", queued, got, sent)
		}
	}
}
