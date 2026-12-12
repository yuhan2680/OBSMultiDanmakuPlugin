package synccheck

import (
	"math"
	"testing"
)

func TestOverlappingAACPriming(t *testing.T) {
	var samples track
	pcm := pcmDetector(2, 48000, &samples)
	const duration = 1024.0 / 48000
	block := make([]byte, 1024*4)
	for i, pts := range []float64{-duration, -duration, 0, duration, 2 * duration} {
		if err := pcm(pts, block); err != nil {
			t.Fatal(err)
		}
		if want := float64(i-1)*duration + .010; math.Abs(samples.last-want) > 1e-6 {
			t.Fatalf("last timestamp %g want %g", samples.last, want)
		}
	}
	if err := pcm(.4, block); err != nil || math.Abs(samples.last-.410) > 1e-6 {
		t.Fatal("forward gap lost")
	}
	if err := pcm(0, block); err != errTime {
		t.Fatal("accepted time reversal")
	}
}

func TestRepeatedAACBufferTimesCannotHideDrift(t *testing.T) {
	var samples track
	pcm := pcmDetector(2, 44100, &samples)
	for i := 0; i < 10; i++ {
		err := pcm(0, make([]byte, 1024*4))
		if err == errTime {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("accepted unbounded overlap")
}
