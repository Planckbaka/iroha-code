package marketplace

import (
	"strings"
	"testing"
)

// A registry that drops a listed entry, accepts a bad kind, or ignores the
// query would make these tests fail.
func TestParseRegistryAndSearch(t *testing.T) {
	raw := []byte(`{
		"schema_version": 1,
		"name": "fixture",
		"entries": [
			{
				"id": "hello-skill",
				"kind": "skill",
				"name": "Hello Skill",
				"version": "1.2.3",
				"description": "Greets the workspace",
				"files": [{"path": "skill.json"}, {"path": "SKILL.md"}]
			},
			{
				"id": "echo-plugin",
				"kind": "plugin",
				"name": "Echo Plugin",
				"version": "0.1.0",
				"description": "Declares no MCP servers",
				"files": [{"path": "plugin.json"}]
			}
		]
	}`)

	reg, err := ParseRegistry(raw)
	if err != nil {
		t.Fatalf("ParseRegistry: %v", err)
	}
	if reg.Name != "fixture" {
		t.Fatalf("name = %q", reg.Name)
	}
	if len(reg.Entries) != 2 {
		t.Fatalf("entries = %d", len(reg.Entries))
	}

	skills := reg.Search("greet", KindSkill)
	if len(skills) != 1 || skills[0].ID != "hello-skill" {
		t.Fatalf("search greet/skill = %+v", skills)
	}
	plugins := reg.Search("", KindPlugin)
	if len(plugins) != 1 || plugins[0].ID != "echo-plugin" {
		t.Fatalf("search all plugins = %+v", plugins)
	}
	if got := reg.Search("missing", ""); len(got) != 0 {
		t.Fatalf("expected no matches, got %+v", got)
	}

	entry, err := reg.Find("hello-skill")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Version != "1.2.3" || len(entry.Files) != 2 {
		t.Fatalf("find = %+v", entry)
	}
	if _, err := reg.Find("nope"); err == nil {
		t.Fatal("expected missing id to error")
	}
}

func TestParseRegistryRejectsBadDocuments(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"bad json", `{`, "parse"},
		{"schema", `{"schema_version":2,"entries":[]}`, "schema_version"},
		{"kind", `{"schema_version":1,"entries":[{"id":"a","kind":"theme","name":"A","version":"1.0.0","files":[{"path":"x"}]}]}`, "kind"},
		{"dup", `{"schema_version":1,"entries":[
			{"id":"a","kind":"skill","name":"A","version":"1.0.0","files":[{"path":"skill.json"}]},
			{"id":"a","kind":"plugin","name":"A","version":"1.0.0","files":[{"path":"plugin.json"}]}
		]}`, "duplicate"},
		{"traversal", `{"schema_version":1,"entries":[{"id":"a","kind":"skill","name":"A","version":"1.0.0","files":[{"path":"../x"}]}]}`, "path"},
		{"version", `{"schema_version":1,"entries":[{"id":"a","kind":"skill","name":"A","version":"latest","files":[{"path":"skill.json"}]}]}`, "version"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseRegistry([]byte(tc.raw))
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}
