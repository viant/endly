package dsunit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/viant/afs"
	"github.com/viant/afs/option"
	"github.com/viant/dsunit"
	"github.com/viant/dsunit/sv"
)

// loadFixtureFiles decodes JSON integers before DSUnit expands or persists the records.
func loadFixtureFiles(resource *dsunit.DatasetResource) (*dsunit.DatasetResource, error) {
	if resource == nil || resource.Resource == nil || resource.DatastoreDatasets == nil || resource.URL == "" {
		return resource, nil
	}

	source := *resource.Resource
	if err := source.Init(); err != nil {
		return nil, err
	}
	ctx := context.Background()
	fs := afs.New()
	files, err := fs.List(ctx, source.URL, option.NewRecursive(false))
	if err != nil {
		return nil, err
	}
	datasets := append([]*dsunit.Dataset(nil), resource.Datasets...)
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		info := dsunit.NewDatafileInfo(file.Name(), resource.Prefix, resource.Postfix)
		if info == nil {
			continue
		}
		var decode func([]byte) ([]map[string]interface{}, error)
		switch info.Ext {
		case "json", "ndjson":
			decode = decodeJSONFixture
		case "csv":
			decode = sv.NewSeparatedValueParser(",").Parse
		case "tsv":
			decode = sv.NewSeparatedValueParser("\t").Parse
		default:
			continue
		}
		content, err := fs.Download(ctx, file)
		if err != nil {
			return nil, err
		}
		if len(content) == 0 {
			continue
		}
		records, err := decode(content)
		if err != nil {
			return nil, fmt.Errorf("load fixture %s: %w", file.URL(), err)
		}
		datasets = append(datasets, dsunit.NewDataset(info.Name, records...))
	}

	// Let DSUnit merge inline Data and mark the resource loaded before restoring its URL.
	loaded := dsunit.NewDatasetResource(resource.Datastore, "", resource.Prefix, resource.Postfix, datasets...)
	loaded.URL = ""
	loaded.Data = resource.Data
	if err := loaded.Load(); err != nil {
		return nil, err
	}
	loaded.Resource = &source
	return loaded, nil
}

func decodeJSONFixture(content []byte) ([]map[string]interface{}, error) {
	content = bytes.TrimSpace(content)
	if len(content) == 0 {
		return nil, io.EOF
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	var records dsunit.Records
	if content[0] == '[' {
		if err := decoder.Decode(&records); err != nil {
			return nil, err
		}
		var extra interface{}
		if err := decoder.Decode(&extra); err != io.EOF {
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("unexpected value after fixture array")
		}
	} else {
		for {
			var record map[string]interface{}
			err := decoder.Decode(&record)
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			records = append(records, record)
		}
	}
	for _, record := range records {
		if _, err := fixtureNumberTypes(record); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func fixtureNumberTypes(value interface{}) (interface{}, error) {
	switch value := value.(type) {
	case json.Number:
		if strings.ContainsAny(value.String(), ".eE") {
			return value.Float64()
		}
		if number, err := value.Int64(); err == nil {
			return number, nil
		}
		if number, err := strconv.ParseUint(value.String(), 10, 64); err == nil {
			return number, nil
		}
	case map[string]interface{}:
		for key, item := range value {
			converted, err := fixtureNumberTypes(item)
			if err != nil {
				return nil, err
			}
			value[key] = converted
		}
	case []interface{}:
		for i, item := range value {
			converted, err := fixtureNumberTypes(item)
			if err != nil {
				return nil, err
			}
			value[i] = converted
		}
	}
	return value, nil
}
