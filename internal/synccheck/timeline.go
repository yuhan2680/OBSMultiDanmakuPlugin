package synccheck

import (
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/abema/go-mp4"
)

var errTimeline = errors.New("原生模式无法可靠还原这段录像的时间轴，请改用 -ffmpeg 模式或选一段未经剪辑的普通 MP4")

// Media Foundation's source reader can ignore leading empty edits, and
// normalize some (but not all) composition offsets. Anchor each first
// decoded frame to the movie timeline, retaining subsequent PTS deltas.
// Support ordinary recorder output. Decline fragmented or edited programs.
func trackStarts(file io.ReaderAt, size int64) (float64, float64, error) {
	boxes, err := children(parts{io.NewSectionReader(file, 0, size)})
	if err != nil || boxes["ftyp"] == nil || boxes["moof"] != nil {
		return 0, 0, errTimeline
	}
	movie, err := children(boxes["moov"])
	var header mp4.Mvhd
	if err != nil || movie["mvex"] != nil || !unpack(movie["mvhd"], &header) || header.Timescale == 0 {
		return 0, 0, errTimeline
	}
	starts := make(map[string]float64)
	for _, raw := range movie["trak"] {
		track, err := children(parts{raw})
		if err != nil {
			return 0, 0, err
		}
		media, err := children(track["mdia"])
		var h mp4.Hdlr
		if err != nil || !unpack(media["hdlr"], &h) {
			return 0, 0, errTimeline
		}
		kind := string(h.HandlerType[:])
		if kind != "vide" && kind != "soun" {
			continue
		}
		if _, duplicate := starts[kind]; duplicate {
			return 0, 0, errTimeline
		}
		var mh mp4.Mdhd
		if !unpack(media["mdhd"], &mh) || mh.Timescale == 0 {
			return 0, 0, errTimeline
		}
		info, err := children(media["minf"])
		if err != nil {
			return 0, 0, err
		}
		table, err := children(info["stbl"])
		if err != nil {
			return 0, 0, err
		}
		offset, err := firstOffset(table["ctts"])
		if err != nil {
			return 0, 0, err
		}
		start := float64(offset) / float64(mh.Timescale)
		if ed := track["edts"]; ed != nil {
			edits, err := children(ed)
			var list mp4.Elst
			if err != nil || !unpack(edits["elst"], &list) {
				return 0, 0, errTimeline
			}
			start, err = applyEdits(start, &list, header.Timescale, mh.Timescale)
			if err != nil {
				return 0, 0, err
			}
		}
		if math.Abs(start) > 4.5 {
			return 0, 0, errTimeline
		}
		starts[kind] = start
	}
	video, vOK := starts["vide"]
	audio, aOK := starts["soun"]
	if !vOK {
		return 0, 0, errVideo
	}
	if !aOK {
		return 0, 0, errAudio
	}
	return video, audio, nil
}

// Read headers only in known containers, with bounded counts and lengths.
// A media data box can be hundreds of MiB. Never copy it into memory.
type parts []*io.SectionReader
type boxList map[string]parts

func children(set parts) (boxList, error) {
	if len(set) != 1 {
		return nil, errTimeline
	}
	r := set[0]
	out := make(boxList)
	for i, pos := 0, int64(0); pos < r.Size(); i++ {
		if i >= 128 {
			return nil, errTimeline
		}
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			return nil, errTimeline
		}
		b, err := mp4.ReadBoxInfo(r)
		if err != nil || b.Size < b.HeaderSize || b.Size > uint64(r.Size()-pos) {
			return nil, errTimeline
		}
		key := string(b.Type[:])
		out[key] = append(out[key], io.NewSectionReader(r, pos+int64(b.HeaderSize), int64(b.Size-b.HeaderSize)))
		pos += int64(b.Size)
	}
	return out, nil
}

func unpack(p parts, b mp4.IBox) bool {
	if len(p) != 1 || p[0].Size() < 4 || p[0].Size() > 4096 {
		return false
	}
	if _, ok := b.(*mp4.Elst); ok {
		var count [4]byte
		if _, err := p[0].ReadAt(count[:], 4); err != nil || binary.BigEndian.Uint32(count[:]) > 2 {
			return false
		}
	}
	_, err := mp4.Unmarshal(p[0], uint64(p[0].Size()), b, mp4.Context{})
	return err == nil
}

func firstOffset(p parts) (int64, error) {
	if p == nil {
		return 0, nil
	}
	if len(p) != 1 {
		return 0, errTimeline
	}
	// Only need the first composition time offset. Avoid reading an
	// unbounded CTTS table for the rest of the movie.
	var raw [16]byte
	if _, err := p[0].ReadAt(raw[:], 0); err != nil || raw[0] > 1 ||
		8+8*int64(binary.BigEndian.Uint32(raw[4:])) != p[0].Size() ||
		binary.BigEndian.Uint32(raw[8:]) == 0 {
		return 0, errTimeline
	}
	n := binary.BigEndian.Uint32(raw[12:])
	if raw[0] == 1 {
		return int64(int32(n)), nil
	}
	return int64(n), nil
}

func applyEdits(origin float64, edits *mp4.Elst, movieRate, trackRate uint32) (float64, error) {
	if len(edits.Entries) < 1 || len(edits.Entries) > 2 {
		return 0, errTimeline
	}
	var lead float64
	for i, e := range edits.Entries {
		if e.MediaRateInteger != 1 || e.MediaRateFraction != 0 {
			return 0, errTimeline
		}
		at := edits.GetMediaTime(i)
		if i == 0 && at == -1 {
			lead = float64(edits.GetSegmentDuration(i)) / float64(movieRate)
			continue
		}
		pos := origin - float64(at)/float64(trackRate)
		// Allow encoder priming, but not an arbitrary cut into media.
		if i != len(edits.Entries)-1 || at < 0 || pos < -0.1 {
			return 0, errTimeline
		}
		return lead + pos, nil
	}
	return 0, errTimeline
}
