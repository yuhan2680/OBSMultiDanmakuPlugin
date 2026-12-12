package synccheck

import (
	"bytes"
	"math"
	"os"
	"testing"

	"github.com/abema/go-mp4"
)

func TestMP4Starts(t *testing.T) {
	f, err := os.Open(clipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	v, a, err := trackStarts(f, stat.Size())
	if err != nil || math.Abs(v) > 1e-6 || math.Abs(a+1024.0/48000) > 1e-6 {
		t.Fatalf("movie origin %v %v %v", v, a, err)
	}
}

func TestReferenceEdit(t *testing.T) {
	empty := mp4.ElstEntry{SegmentDurationV1: 500, MediaTimeV1: -1, MediaRateInteger: 1}
	media := mp4.ElstEntry{MediaTimeV1: 1024, MediaRateInteger: 1}
	edits := &mp4.Elst{FullBox: mp4.FullBox{Version: 1}, EntryCount: 2, Entries: []mp4.ElstEntry{empty, media}}
	start, err := applyEdits(0, edits, 1000, 48000)
	if err != nil || math.Abs(start-(.5-1024.0/48000)) > 1e-6 {
		t.Fatal(start, err)
	}
	for _, entries := range [][]mp4.ElstEntry{nil, {empty}, {media, media}, {empty, empty}, {empty, media, media}, {{MediaRateInteger: 2}}} {
		edits.EntryCount = uint32(len(entries))
		edits.Entries = entries
		if _, err := applyEdits(0, edits, 1000, 48000); err == nil {
			t.Error("accepted ambiguous edits")
		}
	}
}

func TestPartialRecording(t *testing.T) {
	p := track{first: 0, last: 5.4, starts: []float64{.4, 1.6, 2.2, 3.6, 4.2}}
	if !p.covered(5) {
		t.Fatal("expected sufficient recording")
	}
	p.last = 8
	if p.covered(5) {
		t.Fatal("frozen ending accepted")
	}
	p.last = 5.4
	p.first = -2
	if p.covered(5) {
		t.Fatal("silent beginning accepted")
	}
}

func FuzzRecordingTimeline(f *testing.F) {
	clip, err := os.ReadFile(clipPath)
	if err != nil {
		f.Fatal(err)
	}
	// Keep the metadata but remove the mdat payload from the seed.
	if n := bytes.Index(clip, []byte("mdat")); n > 4 {
		f.Add(bytes.Clone(clip[:n-4]))
	}
	f.Add([]byte("\x00\x00\x00\x08ftyp\x00\x00\x00\x08moov"))
	f.Add([]byte("\x00\x00\x00\x01moov"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		v, a, err := trackStarts(bytes.NewReader(raw), int64(len(raw)))
		if err == nil && (math.Abs(v) > 4.5 || math.Abs(a) > 4.5 || math.IsNaN(v) || math.IsNaN(a)) {
			t.Error("accepted unbounded timestamp")
		}
	})
}
