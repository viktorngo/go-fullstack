package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

func TestAddPreservesProjectAndIsIdempotent(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"})
	if err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		manifestName: string(state),
		"go.mod":     "module example.com/team/service\n\ngo 1.27.4\n\nrequire github.com/go-kratos/kratos/v3 v3.0.1\n",
		"README.md":  "Team documentation\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	added, err := addComponents(root, []string{"frontend", "cronjob"})
	if err != nil || !reflect.DeepEqual(added, []string{"cronjob"}) {
		t.Fatalf("add = %v, %v", added, err)
	}
	mode, err := root.ReadFile("cmd/server/cronjob_mode.go")
	if err != nil || !strings.Contains(string(mode), `"example.com/team/service/cmd/server/components/cronjob"`) {
		t.Fatalf("mode file = %s, %v", mode, err)
	}
	readme, err := root.ReadFile("README.md")
	if err != nil || string(readme) != "Team documentation\n" {
		t.Fatalf("README = %s, %v", readme, err)
	}
	mod, err := root.ReadFile("go.mod")
	if err != nil || !strings.Contains(string(mod), "github.com/go-kratos/kratos/v3 v3.0.1") {
		t.Fatalf("go.mod = %s, %v", mod, err)
	}
	if _, err := modfile.Parse("go.mod", mod, nil); err != nil {
		t.Fatalf("patched go.mod is invalid: %v", err)
	}
	current, _, err := readManifest(root)
	if err != nil || !reflect.DeepEqual(current.Components, []string{"cronjob", "frontend"}) {
		t.Fatalf("components = %v, %v", current.Components, err)
	}
	if added, err := addComponents(root, []string{"cronjob"}); err != nil || len(added) != 0 {
		t.Fatalf("repeated add = %v, %v", added, err)
	}
}

func TestAddRejectsFileCollision(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"})
	if err != nil {
		t.Fatal(err)
	}
	if err := root.MkdirAll("internal/biz", 0755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		manifestName:                  string(state),
		"go.mod":                      "module example.com/team/service\n\ngo 1.27.4\n",
		"internal/biz/maintenance.go": "package biz\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := addComponents(root, []string{"cronjob"}); err == nil || !strings.Contains(err.Error(), "internal/biz/maintenance.go already exists") {
		t.Fatalf("collision error = %v", err)
	}
	if _, err := root.Stat("cmd/server/cronjob_mode.go"); !os.IsNotExist(err) {
		t.Fatalf("unexpected component file, stat = %v", err)
	}
	_, current, err := readManifest(root)
	if err != nil || string(current) != string(state) {
		t.Fatalf("manifest = %s, %v", current, err)
	}
}
