package proto

import "testing"

func TestPixelMouseNeedsTheCapability(t *testing.T) {
	for _, caps := range [][]string{nil, {CapPixelMouse}} {
		hello := Hello{Version: 1, MinVersion: 1, Capabilities: caps}
		cc, sc := connect(t, hello, hello)
		s := &Screen{Pane: "p", Revision: 1, Cols: 1, Rows: 1, Cells: make([]Cell, 1),
			Status: Status{Mouse: MouseButtons, MousePixels: true}}
		sent := make(chan error, 1)
		go func() { sent <- sc.conn.SendScreen(s) }()
		in, err := cc.conn.Recv()
		if err != nil {
			t.Fatal(err)
		}
		if err := <-sent; err != nil {
			t.Fatal(err)
		}
		if in.Screen.MousePixels != (caps != nil) || in.Screen.Mouse != MouseButtons || !s.MousePixels {
			t.Errorf("capabilities %v: got %+v, sent %+v", caps, in.Screen.Status, s.Status)
		}
	}
}

func TestAllKeysNeedsTheCapability(t *testing.T) {
	for _, caps := range [][]string{nil, {CapAllKeys}} {
		hello := Hello{Version: 1, MinVersion: 1, Capabilities: caps}
		cc, sc := connect(t, hello, hello)
		s := &Screen{Pane: "p", Revision: 1, Cols: 1, Rows: 1, Cells: make([]Cell, 1),
			Status: Status{Mouse: MouseMotion, AllKeys: true}}
		sent := make(chan error, 1)
		go func() { sent <- sc.conn.SendScreen(s) }()
		in, err := cc.conn.Recv()
		if err != nil {
			t.Fatal(err)
		}
		if err := <-sent; err != nil {
			t.Fatal(err)
		}
		if in.Screen.AllKeys != (caps != nil) || in.Screen.Mouse != MouseMotion || !s.AllKeys {
			t.Errorf("capabilities %v: got %+v, sent %+v", caps, in.Screen.Status, s.Status)
		}
	}
}
