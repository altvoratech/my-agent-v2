package server

import (
	"reflect"
	"testing"
)

func TestTranslateTool(t *testing.T) {
	edits := []any{object{"oldText": "a", "newText": "b"}, object{"oldText": "c", "newText": "d"}}
	for _, tc := range []struct {
		name string
		in   object
		want string
		out  object
	}{
		{"read", object{"path": "x", "limit": 2.0}, "Read", object{"file_path": "x", "limit": 2.0}},
		{"bash", object{"command": "ls"}, "Bash", object{"command": "ls"}},
		{"find", object{"pattern": "*", "path": "src"}, "Glob", object{"pattern": "*", "path": "src"}},
		{"edit", object{"path": "x", "edits": edits}, "Edit", object{"file_path": "x", "old_string": "a\nc", "new_string": "b\nd"}},
		{"ciel_map", object{"path": "x"}, "ciel_map", object{"path": "x"}},
	} {
		if name, out := translateTool(tc.name, tc.in); name != tc.want || !reflect.DeepEqual(out, tc.out) {
			t.Fatalf("%s: %s %v", tc.name, name, out)
		}
	}
	if _, ok := edits[0].(object)["oldText"]; !ok {
		t.Fatal("a entrada original foi alterada")
	}
}
