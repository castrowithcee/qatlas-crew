package server

import (
	"context"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
)

func init() {
	methods[api.MethodTransferList] = exchanged((*exchange.Files).List)
	methods[api.MethodTransferRead] = exchanged((*exchange.Files).Read)
	methods[api.MethodTransferCheck] = exchanged((*exchange.Files).Check)
	methods[api.MethodTransferPut] = exchanged((*exchange.Files).Put)
	methods[api.MethodTransferPart] = exchanged((*exchange.Files).Part)
	methods[api.MethodTransferEnd] = exchanged((*exchange.Files).End)
	methods[api.MethodTransferFinish] = exchanged((*exchange.Files).Finish)
}

// exchanged answers a request from the files of the connection, on a goroutine of its own.
func exchanged[P, R any](do func(*exchange.Files, context.Context, P) (R, error)) handler {
	return handle(func(c *client, p P) (any, error) {
		ctx, cancel := context.WithCancel(context.Background())
		return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) { return do(&c.exchange, ctx, p) })
	})
}
