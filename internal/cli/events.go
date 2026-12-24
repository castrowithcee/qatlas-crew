package cli

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// eventLine is one line of "qcrew events". State.reset means that events are
// lost and the state has to be read again.
type eventLine struct {
	Seq   uint64          `json:"seq"`
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data,omitempty"`
}

func (c *control) eventsCommand(_ api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Long = "Print one JSON line for each event until the session ends. A line with the event\n" +
		"\"state.reset\" means that events are lost and the state has to be read again."
	after := cmd.Flags().Uint64("after", 0, "also print the events with a higher number than this")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		var p api.EventsSubscribe
		if cmd.Flags().Changed("after") {
			p.After = after
		}
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		if err := l.call(api.MethodEventsSubscribe, p, nil); err != nil {
			return err
		}
		return c.follow(l)
	}
}

func (c *control) follow(l *link) error {
	enc := json.NewEncoder(c.stdout)
	enc.SetEscapeHTML(false)
	for {
		in, err := l.conn.Recv()
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return l.lost(err)
		case in.Message == nil || in.Message.Kind != proto.KindEvent:
			continue
		}
		m := in.Message
		if err := enc.Encode(eventLine{Seq: m.Seq, Event: m.Method, Data: m.Params}); err != nil {
			return err
		}
	}
}
