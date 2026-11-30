package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGoWorkUses(t *testing.T) {
	got := goWorkUses("go 1.24.7\n\nuse (\n\t.\n\t../frontiirgopackages // shared\n\t\"../rtdatacore\"\n)\nuse ./tools\n")
	want := []string{".", "../frontiirgopackages", "../rtdatacore", "./tools"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("goWorkUses = %q, want %q", got, want)
	}
}

// A go.work naming a folder this machine does not have turns the workspace
// off for the build; one whose folders all exist is used as is.
func TestGoWorkEnv(t *testing.T) {
	root := t.TempDir()
	svc := filepath.Join(root, "svc")
	for _, d := range []string{svc, filepath.Join(root, "lib")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(work string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(svc, "go.mod"), []byte("module example.com/svc\n\ngo 1.24\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(svc, "go.work"), []byte(work), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOWORK", "")

	write("go 1.24\n\nuse (\n\t.\n\t../lib\n)\n")
	if got := goWorkEnv(svc); got != nil {
		t.Errorf("all folders exist: goWorkEnv = %q, want nothing", got)
	}
	write("go 1.24\n\nuse (\n\t.\n\t../lib\n\t../rtdatacore\n)\n")
	if got := goWorkEnv(svc); !reflect.DeepEqual(got, []string{"GOWORK=off"}) {
		t.Errorf("../rtdatacore missing: goWorkEnv = %q, want GOWORK=off", got)
	}
}
