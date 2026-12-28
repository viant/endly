package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"github.com/viant/endly/model/location"
)

// PatchJSONRequest edits existing object fields. Preview is the default.
type PatchJSONRequest struct {
	Source  *location.Resource
	Apply   bool
	Updates []JSONUpdate
	Remove  []string
}

type JSONUpdate struct {
	Path     string
	Expected string
	Value    string
}

type PatchJSONResponse struct {
	Changed []string
	Applied bool
}

var fieldPath = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]*(\.[a-zA-Z_][a-zA-Z0-9_-]*)*$`)

func patchJSON(r *PatchJSONRequest) (*PatchJSONResponse, error) {
	if r.Source == nil || r.Source.Scheme() != "file" {
		return nil, fmt.Errorf("patchJSON requires a local file")
	}
	path := r.Source.Path()
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular JSON file")
	}
	original, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !json.Valid(original) {
		return nil, fmt.Errorf("invalid JSON input")
	}
	result := &PatchJSONResponse{}
	next := original
	for _, u := range r.Updates {
		if !fieldPath.MatchString(u.Path) {
			return nil, fmt.Errorf("invalid JSON field path")
		}
		old := gjson.GetBytes(next, u.Path)
		if old.Type != gjson.String || old.Str != u.Expected {
			return nil, fmt.Errorf("unexpected or missing string at %s", u.Path)
		}
		if old.Str == u.Value {
			continue
		}
		next, err = sjson.SetBytes(next, u.Path, u.Value)
		if err != nil {
			return nil, err
		}
		result.Changed = append(result.Changed, u.Path)
	}
	for _, key := range r.Remove {
		if !fieldPath.MatchString(key) {
			return nil, fmt.Errorf("invalid JSON field path")
		}
		if !gjson.GetBytes(next, key).Exists() {
			continue
		}
		next, err = sjson.DeleteBytes(next, key)
		if err != nil {
			return nil, err
		}
		result.Changed = append(result.Changed, key)
	}
	if !json.Valid(next) {
		return nil, fmt.Errorf("invalid JSON output")
	}
	if !r.Apply || bytes.Equal(next, original) {
		return result, nil
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".patch-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(next)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(temp.Name(), info.Mode().Perm()); err != nil {
		return nil, err
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(current, original) {
		return nil, fmt.Errorf("JSON changed during update")
	}
	if err = os.Rename(temp.Name(), path); err != nil {
		return nil, err
	}
	result.Applied = true
	return result, nil
}
