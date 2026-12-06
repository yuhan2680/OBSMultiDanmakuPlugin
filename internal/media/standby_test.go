package media

import "testing"

func TestUnpairPreservesPublisherBeforeFirstFrame(t *testing.T) {
	e := New()
	base := startEngine(t, e)
	first, err := publisher(base, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	stopped := e.StopIfUnpublished()
	first.Close()
	if stopped {
		t.Fatal("standby cleanup interrupted an authenticated RTMP publisher")
	}
	waitFor(t, func() bool { return e.Status().Input == "WAITING_FOR_INPUT" })
	if !e.StopIfUnpublished() || e.Status().Input != "IDLE" {
		t.Fatal("standby listener was not released")
	}
}
