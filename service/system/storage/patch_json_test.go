package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/viant/endly/model/location"
)

func TestPatchJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.json")
	const original = `{"x-y":{"rev":"old","bundle":{"a":1}}, "z":{"rev":"old"}}`
	if err := os.WriteFile(path, []byte(original), 0640); err != nil {
		t.Fatal(err)
	}
	check := func(expected string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || string(data) != expected {
			t.Fatalf("unexpected data: %s, %v", data, err)
		}
	}
	req := &PatchJSONRequest{Source: location.NewResource(path), Updates: []JSONUpdate{{Path: "x-y.rev", Expected: "old", Value: "new"}}, Remove: []string{"x-y.bundle"}}
	result, err := patchJSON(req)
	if err != nil || result.Applied || len(result.Changed) != 2 {
		t.Fatalf("preview: %v, %v", result, err)
	}
	check(original)
	req.Apply = true
	req.Updates = append(req.Updates, JSONUpdate{Path: "z.rev", Expected: "stale", Value: "bad"})
	if _, err = patchJSON(req); err == nil {
		t.Fatal("expected stale value error")
	}
	check(original)
	req.Updates = req.Updates[:1]
	result, err = patchJSON(req)
	if err != nil || !result.Applied {
		t.Fatalf("apply: %v, %v", result, err)
	}
	check(`{"x-y":{"rev":"new"}, "z":{"rev":"old"}}`)
	req.Updates[0].Expected = "new"
	result, err = patchJSON(req)
	if err != nil || result.Applied || len(result.Changed) != 0 {
		t.Fatalf("no-op: %v, %v", result, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0640 {
		t.Fatal("file permissions changed")
	}
}
