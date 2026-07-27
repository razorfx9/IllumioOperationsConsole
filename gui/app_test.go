package gui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortableFolderForArtifactOpensContainingRunDirectory(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	runDir := filepath.Join(dataDir, "runs", "wkld export Ω")
	if err := os.MkdirAll(runDir, 0700); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(runDir, "workloads.csv")
	if err := os.WriteFile(artifact, []byte("hostname\nserver-1\n"), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := portableFolderForPath(artifact, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Clean(runDir)
	if got != want {
		t.Fatalf("artifact folder = %q, want %q", got, want)
	}
}

func TestPortableFolderRejectsFilesOutsideDataDirectory(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.csv")
	if err := os.WriteFile(outside, []byte("value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := portableFolderForPath(outside, dataDir); err == nil {
		t.Fatal("file outside portable data directory was accepted")
	}
}
