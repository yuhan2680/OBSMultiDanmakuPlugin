package huya

import (
	"encoding/binary"
	"unicode/utf8"
)

// The public push frames use Tars/JCE (tag in the high nibble, type in
// the low nibble). Parse the subset needed here, without an RPC runtime.
// Slices borrow a single bounded packet and never escape into chat.Event.
const (
	tByte = iota
	tShort
	tInt
	tLong
	tFloat
	tDouble
	tStr8
	tStr32
	tMap
	tList
	tStruct
	tEnd
	tZero
	tBytes
)

const (
	maxFrame = 512 << 10
	maxNodes = 8192
	maxDepth = 12
)

type field struct {
	tag, kind byte
	number    int64
	raw       []byte
	children  fields
}

type fields []field

func (fs fields) at(tag byte) field {
	for _, f := range fs {
		if f.tag == tag {
			return f
		}
	}
	return field{kind: 0xff}
}

func (f field) integer() (int64, bool) {
	return f.number, f.kind <= tLong || f.kind == tZero
}

func (f field) missing() bool { return f.kind == 0xff }

func (f field) str(limit int) (string, bool) {
	if (f.kind != tStr8 && f.kind != tStr32) || len(f.raw) > limit || !utf8.Valid(f.raw) {
		return "", false
	}
	return string(f.raw), true
}

type cursor struct {
	left  []byte
	nodes int
}

func parse(data []byte) fields {
	if len(data) == 0 || len(data) > maxFrame {
		return nil
	}
	c := cursor{left: data, nodes: maxNodes}
	fs, ok := c.object(0)
	if !ok {
		return nil
	}
	return fs
}

// Every leaf, container and size prefix consumes budget before nesting or
// allocating. Reject duplicate struct fields, including extended tags.
func (c *cursor) object(depth int) (fields, bool) {
	var fs fields
	var used [4]uint64
	for len(c.left) > 0 {
		f, ok := c.field(depth)
		if !ok {
			return nil, false
		}
		if f.kind == tEnd {
			return fs, depth != 0 && f.tag == 0
		}
		word, bit := f.tag/64, uint64(1)<<(f.tag%64)
		if used[word]&bit != 0 {
			return nil, false
		}
		used[word] |= bit
		fs = append(fs, f)
	}
	return fs, depth == 0
}

func (c *cursor) take(n int) ([]byte, bool) {
	if n < 0 || n > len(c.left) {
		return nil, false
	}
	part := c.left[:n:n]
	c.left = c.left[n:]
	return part, true
}

func (c *cursor) length(depth int) (int, bool) {
	if len(c.left) < 1 || (c.left[0] > tInt && c.left[0] != tZero) {
		return 0, false
	}
	f, ok := c.field(depth)
	return int(f.number), ok && f.number >= 0 && f.number <= int64(len(c.left))
}

func (c *cursor) field(depth int) (field, bool) {
	var f field
	if depth > maxDepth || len(c.left) < 1 || c.nodes <= 0 {
		return f, false
	}
	c.nodes--
	f.tag, f.kind = c.left[0]>>4, c.left[0]&15
	c.left = c.left[1:]
	if f.tag == 15 {
		if len(c.left) == 0 || c.left[0] < 15 {
			return f, false
		}
		f.tag = c.left[0]
		c.left = c.left[1:]
	}
	var ok bool
	switch f.kind {
	case tByte, tShort, tInt, tLong, tFloat, tDouble:
		b, ok := c.take([...]int{1, 2, 4, 8, 4, 8}[f.kind])
		if !ok {
			return f, false
		}
		switch f.kind {
		case tByte:
			f.number = int64(int8(b[0]))
		case tShort:
			f.number = int64(int16(binary.BigEndian.Uint16(b)))
		case tInt:
			f.number = int64(int32(binary.BigEndian.Uint32(b)))
		case tLong:
			f.number = int64(binary.BigEndian.Uint64(b))
		}
		return f, true
	case tStr8:
		b, have := c.take(1)
		if !have {
			return f, false
		}
		f.raw, ok = c.take(int(b[0]))
	case tStr32:
		b, have := c.take(4)
		if !have {
			return f, false
		}
		f.raw, ok = c.take(int(binary.BigEndian.Uint32(b)))
	case tBytes:
		if len(c.left) == 0 || c.left[0] != tByte {
			return f, false
		}
		c.left = c.left[1:]
		n, valid := c.length(depth + 1)
		if !valid {
			return f, false
		}
		f.raw, ok = c.take(n)
	case tList, tMap:
		n, valid := c.length(depth + 1)
		if !valid {
			return f, false
		}
		if f.kind == tMap {
			n *= 2
		}
		if n > c.nodes || n > len(c.left) {
			return f, false
		}
		for i := 0; i < n; i++ {
			item, valid := c.field(depth + 1)
			want := byte(0)
			if f.kind == tMap {
				want = byte(i % 2)
			}
			if !valid || item.kind == tEnd || item.tag != want {
				return f, false
			}
			f.children = append(f.children, item)
		}
		return f, true
	case tStruct:
		f.children, ok = c.object(depth + 1)
	case tEnd, tZero:
		return f, true
	default:
		return f, false
	}
	return f, ok
}
