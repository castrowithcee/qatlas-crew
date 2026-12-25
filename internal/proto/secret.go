package proto

import (
	"encoding/binary"
	"fmt"
)

// sendSecret writes a request with Secret. It does not use the JSON encoder, which keeps its buffers.
func (c *Conn) sendSecret(m *Message) error {
	defer clear(m.Params)
	if err := m.validate(); err != nil {
		return err
	}
	head := fmt.Appendf(make([]byte, headerLen), `{"kind":%q,"id":%d,"method":%q,"params":`, m.Kind, m.ID, m.Method)
	size := len(head) + len(m.Params) + 1
	if size-headerLen > MaxFrame {
		return ErrFrameTooLarge
	}
	buf := append(make([]byte, 0, size), head...)
	defer clear(buf[:size])
	buf = append(append(buf, m.Params...), '}')
	binary.BigEndian.PutUint32(buf, uint32(size-headerLen))
	buf[4] = byte(FrameControl)
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err := c.rw.Write(buf)
	return c.why(err)
}
