package compiler_test

import (
	"strconv"
	"testing"

	"github.com/viant/endly"
)

func TestNativeEqualityInteger(t *testing.T) {
	state := endly.NewDefaultState(nil)
	state["record"] = map[string]interface{}{"version": int64(1)}
	for expression, want := range map[string]bool{
		"$record.version = 1": true, "$record.version == 1": true, "$record.version:1": true,
		"$record.version != 1": false, "$record.version <> 1": false, "$record.version:!1": false,
		"$record.version = 2": false, "$record.version != 2": true,
	} {
		got, present, err := nativeCriterion(t, state, expression)
		if err != nil || !present || got != want {
			t.Errorf("%s: got %v present=%v err=%v want=%v", expression, got, present, err, want)
		}
	}
	state["record"] = map[string]interface{}{"version": int64(9007199254740993)}
	for expression, want := range map[string]bool{"$record.version = 9007199254740993": true, "$record.version = 9007199254740992": false, "$record.version = 9223372036854775808": false, "$record.version = 1.5": false, "$record.version = '9007199254740993'": false} {
		got, present, err := nativeCriterion(t, state, expression)
		if err != nil || !present || got != want {
			t.Errorf("%s: got=%v present=%v err=%v want=%v", expression, got, present, err, want)
		}
	}
}

func TestNativeEqualityCompatibility(t *testing.T) {
	type namedInt int64
	type namedString string
	tests := []struct {
		name string
		x, y interface{}
		want bool
	}{
		{"int64/int", int64(1), int(1), true}, {"different int64/int", int64(1), int(2), false},
		{"negative", int64(-1), int(-1), true},
		{"int64/string", int64(1), "1", false}, {"int64/float", int64(1), float64(1), false},
		{"int64/bool", int64(1), true, false}, {"int64/nil", int64(0), nil, false},
		{"int64/named", int64(1), namedInt(1), false}, {"named/int", namedInt(1), int(1), false},
		{"named/same", namedInt(1), namedInt(1), true}, {"named string", namedString("1"), "1", false},
		{"int/string", 1, "1", true}, {"int/float truncation", 1, 1.9, true},
		{"int/non numeric", 0, "invalid", true}, {"int/nil", 0, nil, true}, {"int/bool", 1, true, true},
		{"string/int", "1", 1, true}, {"float/string", 1.5, "1.5", true}, {"bool/string", true, "true", true},
		{"nil/nil", nil, nil, true}, {"nil/int", nil, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			state := endly.NewDefaultState(nil)
			state["x"], state["y"] = tc.x, tc.y
			for expression, want := range map[string]bool{"$x = $y": tc.want, "$x != $y": !tc.want} {
				got, present, err := nativeCriterion(t, state, expression)
				if err != nil || !present || got != want {
					t.Fatalf("%s: got %v present=%v err=%v want=%v", expression, got, present, err, want)
				}
			}
		})
	}
	state := endly.NewDefaultState(nil)
	got, present, err := nativeCriterion(t, state, "$missing = $absent")
	if err != nil || present || got != false {
		t.Fatalf("absent operands: got=%v present=%v err=%v", got, present, err)
	}
}

func TestNativeEqualityLargeConcreteInt(t *testing.T) {
	if strconv.IntSize != 64 {
		t.Skip("large concrete int operands require a 64-bit int")
	}
	large := int64(9007199254740993)
	state := endly.NewDefaultState(nil)
	state["x"] = large
	for _, tc := range []struct {
		name  string
		value int64
		want  bool
	}{
		{"exact", large, true}, {"neighbor", large - 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state["y"] = int(tc.value)
			got, present, err := nativeCriterion(t, state, "$x = $y")
			if err != nil || !present || got != tc.want {
				t.Fatalf("got=%v present=%v err=%v want=%v", got, present, err, tc.want)
			}
		})
	}
}
