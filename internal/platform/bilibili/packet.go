package bilibili

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"

	"github.com/andybalholm/brotli"
)

const (
	headerSize       = 16
	maxWire          = 1 << 20
	maxDecoded       = 4 << 20
	maxPackets       = 4096
	opHeartbeat      = 2
	opHeartbeatReply = 3
	opEvent          = 5
	opAuth           = 7
	opAuthReply      = 8
)

var errFrame = errors.New("哔哩哔哩返回了无效或过大的弹幕帧")

func packet(op uint32, body []byte) []byte {
	buf := make([]byte, headerSize+len(body))
	binary.BigEndian.PutUint32(buf[:4], uint32(len(buf)))
	binary.BigEndian.PutUint16(buf[4:6], headerSize)
	binary.BigEndian.PutUint16(buf[6:8], 1)
	binary.BigEndian.PutUint32(buf[8:12], op)
	binary.BigEndian.PutUint32(buf[12:16], 1)
	copy(buf[headerSize:], body)
	return buf
}

type frameBudget struct {
	decoded int
	packets int
}

func decodeFrame(data []byte, visit func(uint32, []byte) error) error {
	if len(data) == 0 || len(data) > maxWire {
		return errFrame
	}
	budget := frameBudget{decoded: maxDecoded, packets: maxPackets}
	return budget.walk(data, 0, visit)
}

func (b *frameBudget) walk(data []byte, depth int, visit func(uint32, []byte) error) error {
	for len(data) > 0 {
		if len(data) < headerSize || b.packets == 0 {
			return errFrame
		}
		b.packets--
		n := int64(binary.BigEndian.Uint32(data[:4]))
		h := int64(binary.BigEndian.Uint16(data[4:6]))
		if h < headerSize || n < h || n > int64(len(data)) {
			return errFrame
		}
		version := binary.BigEndian.Uint16(data[6:8])
		op := binary.BigEndian.Uint32(data[8:12])
		body := data[h:n]
		data = data[n:]
		switch version {
		case 0, 1:
			if err := visit(op, body); err != nil {
				return err
			}
			// Some heartbeat replies append the echoed "{}" outside the packet length.
			if op == opHeartbeatReply && bytes.Equal(data, []byte("{}")) {
				return nil
			}
		case 2, 3:
			if op != opEvent || depth >= 2 {
				return errFrame
			}
			var r io.Reader
			if version == 2 {
				z, err := zlib.NewReader(bytes.NewReader(body))
				if err != nil {
					return errFrame
				}
				r = z
			} else {
				r = brotli.NewReader(bytes.NewReader(body))
			}
			plain, err := io.ReadAll(io.LimitReader(r, int64(b.decoded)+1))
			if z, ok := r.(io.Closer); ok {
				z.Close()
			}
			if err != nil || len(plain) == 0 || len(plain) > b.decoded {
				return errFrame
			}
			b.decoded -= len(plain)
			if err = b.walk(plain, depth+1, visit); err != nil {
				return err
			}
		default:
			return errFrame
		}
	}
	return nil
}
