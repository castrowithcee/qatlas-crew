package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

var (
	// ErrOutdated means that the server of a machine cannot copy files yet.
	ErrOutdated = errors.New("the server there needs a newer version of qcrew to copy files")
	// ErrLost means that the connection broke off.
	ErrLost = errors.New("the connection has ended")
)

// Source reads files and folders. What it says about them is untrusted.
type Source interface {
	List(context.Context, api.TransferList) (api.TransferListed, error)
	Read(context.Context, api.TransferRead) (api.TransferContents, error)
}

// Target makes them. It checks by itself that nothing leaves its folder and that nothing is replaced unasked.
type Target interface {
	Check(context.Context, api.TransferCheck) (api.TransferNames, error)
	Put(context.Context, api.TransferPut) (api.TransferOutcomes, error)
	Part(context.Context, api.TransferPart) (api.TransferOutcome, error)
	End(context.Context, api.TransferEnd) (api.TransferOutcome, error)
	// Finish removes the originals of what was copied within the machine.
	Finish(context.Context, api.TransferFinish) (api.TransferOutcomes, error)
}

// Side is one end of a transfer. Its methods are called from several goroutines. An error means that the request as
// a whole failed; what became of one entry is in the result. Close gives up what is not finished.
type Side interface {
	Source
	Target
	Close() error
}

// maxRequests is below what a server allows on one connection.
const maxRequests = 48

// server is the Side of a machine with a server.
type server struct {
	conn  *proto.Conn
	out   chan *proto.Message // holds as many as there are slots, so nobody waits for the line
	slots chan struct{}       // one is held for each request until its answer
	ended chan struct{}

	mu      sync.Mutex
	last    uint64
	waiting map[uint64]chan *proto.Message
	err     error // valid once ended is closed
}

// Over is the Side at the other end of conn, which belongs to it from now on. The error is ErrOutdated without
// proto.CapTransfer.
func Over(conn *proto.Conn) (Side, error) {
	if !conn.Agreed().Has(proto.CapTransfer) {
		_ = conn.Close()
		return nil, ErrOutdated
	}
	s := &server{
		conn: conn, out: make(chan *proto.Message, maxRequests), slots: make(chan struct{}, maxRequests),
		ended: make(chan struct{}), waiting: map[uint64]chan *proto.Message{},
	}
	go s.read()
	go s.write()
	return s, nil
}

func (s *server) read() {
	defer close(s.ended)
	for {
		in, err := s.conn.Recv()
		if err != nil {
			s.err = fmt.Errorf("%w (%w)", ErrLost, err)
			return
		}
		if in.Message == nil || in.Message.Kind != proto.KindResponse {
			continue
		}
		s.mu.Lock()
		ch := s.waiting[in.Message.ID]
		delete(s.waiting, in.Message.ID)
		s.mu.Unlock()
		if ch != nil {
			ch <- in.Message
			<-s.slots
		}
	}
}

func (s *server) write() {
	for {
		select {
		case <-s.ended:
			return
		case m := <-s.out:
			if s.conn.Send(m) != nil {
				_ = s.conn.Close() // which ends read
				return
			}
		}
	}
}

func (s *server) Close() error {
	err := s.conn.Close()
	<-s.ended
	return err
}

// request sends a request and waits for its result.
func request[R any](ctx context.Context, s *server, method string, params any) (out R, err error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return out, err
	}
	select {
	case s.slots <- struct{}{}:
	case <-s.ended:
		return out, s.err
	case <-ctx.Done():
		return out, ctx.Err()
	}
	answer := make(chan *proto.Message, 1)
	s.mu.Lock()
	s.last++
	id := s.last
	s.waiting[id] = answer
	s.mu.Unlock()
	s.out <- &proto.Message{Kind: proto.KindRequest, ID: id, Method: method, Params: raw}
	select {
	case m := <-answer:
		return result[R](m)
	case <-s.ended:
		return out, s.err
	case <-ctx.Done():
		return out, ctx.Err()
	}
}

func result[R any](m *proto.Message) (out R, err error) {
	if m.Error != nil {
		if m.Error.Code == api.CodeUnknownMethod {
			return out, ErrOutdated
		}
		return out, m.Error
	}
	if err := json.Unmarshal(m.Result, &out); err != nil {
		return out, errAnswer
	}
	return out, nil
}

func (s *server) List(ctx context.Context, p api.TransferList) (api.TransferListed, error) {
	return request[api.TransferListed](ctx, s, api.MethodTransferList, p)
}

func (s *server) Read(ctx context.Context, p api.TransferRead) (api.TransferContents, error) {
	return request[api.TransferContents](ctx, s, api.MethodTransferRead, p)
}

func (s *server) Check(ctx context.Context, p api.TransferCheck) (api.TransferNames, error) {
	return request[api.TransferNames](ctx, s, api.MethodTransferCheck, p)
}

func (s *server) Put(ctx context.Context, p api.TransferPut) (api.TransferOutcomes, error) {
	return request[api.TransferOutcomes](ctx, s, api.MethodTransferPut, p)
}

func (s *server) Part(ctx context.Context, p api.TransferPart) (api.TransferOutcome, error) {
	return request[api.TransferOutcome](ctx, s, api.MethodTransferPart, p)
}

func (s *server) End(ctx context.Context, p api.TransferEnd) (api.TransferOutcome, error) {
	return request[api.TransferOutcome](ctx, s, api.MethodTransferEnd, p)
}

func (s *server) Finish(ctx context.Context, p api.TransferFinish) (api.TransferOutcomes, error) {
	return request[api.TransferOutcomes](ctx, s, api.MethodTransferFinish, p)
}
