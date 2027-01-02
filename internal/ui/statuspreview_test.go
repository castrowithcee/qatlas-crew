package ui

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/client/preview"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// startingPreview asks for a preview of a file of a machine whose connection never comes, so that it keeps starting.
func (f *fixture) startingPreview(machine string) {
	f.t.Helper()
	f.model.previews.all.Start(preview.Order{Folder: "/", File: "a.html", From: transfer.Place{Machine: machine,
		Open: func(ctx context.Context) (transfer.Side, error) { <-ctx.Done(); return nil, ctx.Err() }}})
	f.t.Cleanup(f.model.previews.all.Close)
	f.model.relayout()
}

// wantGlobe checks that the status line shows the globe, or does not.
func (f *fixture) wantGlobe(shows bool) {
	f.t.Helper()
	c := newCanvas(f.model.width, f.model.height, f.model.method) // without settle, which a fleet does its own way
	f.model.draw(c)
	var row strings.Builder
	for _, cell := range c.Lines[f.model.height-1] {
		row.WriteString(cell.Content)
	}
	if got := strings.Contains(row.String(), f.model.iconStyles().Icon(icons.Globe)); got != shows {
		f.t.Errorf("globe %t, want %t: %q", got, shows, row.String())
	}
}

// wantPreviewTip checks the tooltip of the globe, which never has the address.
func (f *fixture) wantPreviewTip(want string) {
	f.t.Helper()
	_, tip, _ := f.model.statusTip(statusPreview)
	if tip != want || strings.Contains(tip, "http") {
		f.t.Errorf("tooltip %q, want %q", tip, want)
	}
}

// stopByGlobe ends the preview with two clicks.
func (f *fixture) stopByGlobe() {
	f.t.Helper()
	f.on("status:" + statusPreview)
	f.wantEntries(stopPreview)
	f.choose(stopPreview)
}

func TestGlobeFollowsThePreview(t *testing.T) {
	f := startPreviews(t, wide, false)
	f.model.side.Host = "example\x1b.com"
	f.wantGlobe(false)
	f.preview("demo/docs/orders.html", false)
	f.wantGlobe(true)
	f.wantPreviewTip("Preview in the browser runs: orders.html on example.com")
	f.chooses("Close")
	f.wantGlobe(true)
	f.preview("demo/b.svg", false) // another file of the same git project
	f.wantPreviewTip("Preview in the browser runs: b.svg on example.com")
	f.chooses("Close")
	f.preview("plain/c.html", true)
	f.wantPreviewTip("Safe preview in the browser runs: c.html on example.com")
	f.chooses("Close")
	f.preview("demo/.hidden.html", true) // refused, the other one stays
	f.send(keys("esc")...)
	f.wantPreviewTip("Safe preview in the browser runs: c.html on example.com")
	f.stopByGlobe()
	f.wantGlobe(false)
	if f.model.previewing() || !portFree(f.port) {
		t.Error("the preview still runs")
	}
}

func TestGlobeGoesWithEveryEnd(t *testing.T) {
	for name, end := range map[string]func(*previews){
		"window": func(f *previews) { f.chooses(stopPreview) },
		"host": func(f *previews) {
			f.chooses("Close")
			f.host(func(h areaHost) { h.StopPreview() })
		},
		"actions": func(f *previews) {
			f.chooses("Close")
			f.send(does((*Model).stopPreview))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := startPreviews(t, wide, false)
			f.preview("demo/b.svg", false)
			f.wantGlobe(true)
			end(f)
			f.wantGlobe(false)
		})
	}
}

func TestNoGlobeForAPreviewThatFails(t *testing.T) {
	f := startPreviews(t, wide, true)
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(f.port)))
	if err != nil {
		t.Fatal(err)
	}
	f.preview("demo/b.svg", false)
	_ = l.Close()
	f.send(keys("esc")...)
	f.wantGlobe(false)
}

// A preview that starts shows already, wherever the user looks, and ends with its machine.
func TestGlobeEverywhere(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t, "two")
		f.startingPreview(f.id("one"))
		f.wantGlobe(true) // the Files window
		f.wantPreviewTip("Preview in the browser runs: a.html on one")
		f.stopByGlobe()
		f.wantGlobe(false)
		f.startingPreview(f.id("one"))
		f.goTo("two")
		f.wantGlobe(true)
		f.send(does(func(m *Model) { m.do("fullscreen") }))
		f.wantGlobe(true)
		f.refuse["two"] = errors.New("no route") // the machine on screen does nothing, the globe still does
		f.servers["two"].Close()
		f.settle()
		if !f.model.away() {
			t.Fatal("two is not away")
		}
		f.wantGlobe(true)
		f.stopByGlobe()
		f.wantGlobe(false)

		f.startingPreview("removed")
		f.send(wakeMsg{})
		f.wantGlobe(false)
	})
}

func TestGlobeInLittleRoom(t *testing.T) {
	for _, width := range []int{160, 70, 40} {
		f, _, _ := startStatus(t, width)
		f.model.side.Updates = &Updates{Running: "1.0.0"}
		f.stand(statusStands["dirty"])
		f.startingPreview("")
		f.wantGlobe(true)
		f.model.do("fullscreen")
		f.wantGlobe(true)
		if width > 40 {
			f.stopByGlobe()
			f.wantGlobe(false)
			continue
		}
		f.tap(f.find("unfull")) // the narrow view only shows it
		f.settle()
		if f.model.full || !f.model.previewing() {
			t.Error("a tap on the line leads back and ends nothing")
		}
	}
}
