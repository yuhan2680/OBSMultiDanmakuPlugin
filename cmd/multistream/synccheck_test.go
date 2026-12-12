package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckRecordingsHidesNames(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "private-room-&-filename.m3u8")
	if err := os.WriteFile(name, []byte("#EXTM3U"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, jsonResult := range []bool{true, false} {
		var out bytes.Buffer
		err := checkRecordings(t.Context(), &out, []string{name, "https://private-room.invalid/movie.mp4"}, false, jsonResult)
		if err == nil || strings.Contains(out.String()+err.Error(), "private-room") || strings.Contains(out.String(), dir) {
			t.Fatal("input disclosed or non-recording allowed")
		}
		if !jsonResult {
			if strings.Count(out.String(), "无法判断") != 2 {
				t.Error("expected an explanation for each sample")
			}
			continue
		}
		var r struct {
			LimitMS int           `json:"limitMs"`
			Samples []measurement `json:"samples"`
		}
		if json.Unmarshal(out.Bytes(), &r) != nil || r.LimitMS != 125 || len(r.Samples) != 2 {
			t.Fatalf("invalid report %s", out.String())
		}
		for i, m := range r.Samples {
			if m.Sample != i+1 || m.Problem == "" || m.Result != nil {
				t.Error("missing evidence was reported as a measurement")
			}
		}
	}
}
