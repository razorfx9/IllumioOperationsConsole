package gui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildArgumentsKeepsValuesAsSeparateArguments(t *testing.T) {
	root := t.TempDir()
	paths, err := NewPortablePathsAt(root)
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "unicode run Ω")
	if err := os.MkdirAll(runDir, 0700); err != nil {
		t.Fatal(err)
	}
	request := RunRequest{
		Command:   "wkld-import",
		Arguments: []string{`C:\Input Files\workloads Ω.csv`},
		Flags: map[string]any{
			"out": "both", "debug": true, "pce": "injected", "config-file": "wrong", "empty": "",
		},
		PCEs: []string{"production pce"},
	}
	got, err := buildArguments(request, "production pce", paths, runDir)
	if err != nil {
		t.Fatal(err)
	}
	wantPrefix := []string{"wkld-import", `C:\Input Files\workloads Ω.csv`, "--debug", "--out", "both", "--pce", "production pce"}
	if !reflect.DeepEqual(got[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("argument prefix\n got: %#v\nwant: %#v", got[:len(wantPrefix)], wantPrefix)
	}
	joined := strings.Join(got, " ")
	if strings.Contains(joined, "injected") || strings.Contains(joined, "wrong") {
		t.Fatalf("reserved flag leaked into arguments: %s", joined)
	}
}

func TestApplyAddsSingleNonInteractiveSafetyPair(t *testing.T) {
	paths, err := NewPortablePathsAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := RunRequest{Command: "label-import", Apply: true, Confirmed: true}
	got, err := buildArguments(request, "", paths, paths.RunsDir)
	if err != nil {
		t.Fatal(err)
	}
	if count(got, "--update-pce") != 1 || count(got, "--no-prompt") != 1 {
		t.Fatalf("unexpected safety flags: %#v", got)
	}
}

func TestPCEAddExistingAPIKeyModeAndDefaultPortReachWorker(t *testing.T) {
	paths, err := NewPortablePathsAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := RunRequest{
		Command: "pce-add",
		Flags: map[string]any{
			"api-key":  true,
			"api-user": "api_1a2b3c4d5e6f7g8h9",
			"fqdn":     "pce.example.test",
			"name":     "lab",
			"org":      "1",
		},
		SecretFlags: map[string]string{"api-secret": "do-not-put-on-command-line"},
	}
	got, err := buildArguments(request, "", paths, paths.RunsDir)
	if err != nil {
		t.Fatal(err)
	}
	if count(got, "--api-key") != 1 {
		t.Fatalf("existing API-key mode was not forwarded: %#v", got)
	}
	if valueAfter(got, "--port") != "8443" {
		t.Fatalf("default PCE port was not forwarded: %#v", got)
	}
	joined := strings.Join(got, " ")
	if strings.Contains(joined, request.SecretFlags["api-secret"]) || strings.Contains(joined, "--api-secret") {
		t.Fatalf("API secret leaked into worker command line: %s", joined)
	}
}

func TestUnconfirmedMutationIsRejected(t *testing.T) {
	if !requestNeedsConfirmation(RunRequest{Apply: true}) {
		t.Fatal("apply request should need confirmation")
	}
	if !requestNeedsConfirmation(RunRequest{Flags: map[string]any{"clean": true}}) {
		t.Fatal("clean request should need confirmation")
	}
	if requestNeedsConfirmation(RunRequest{Flags: map[string]any{"clean": false}}) {
		t.Fatal("disabled clean flag should not need confirmation")
	}
	if !requestNeedsConfirmation(RunRequest{Command: "pce-add", Flags: map[string]any{"email": "operator@example.test"}}) {
		t.Fatal("PCE API-key generation should need confirmation")
	}
	if requestNeedsConfirmation(RunRequest{Command: "pce-add", Flags: map[string]any{"api-key": true}}) {
		t.Fatal("validating an existing PCE API key should not be classified as an external mutation")
	}
}

func TestRedactArguments(t *testing.T) {
	input := []string{"vmsync", "--password", "sword fish", "--url", "https://example.test", "--client-secret=hidden", "--key", "pan-key"}
	got := strings.Join(RedactArguments(input), " ")
	for _, secret := range []string{"sword fish", "hidden", "pan-key"} {
		if strings.Contains(got, secret) {
			t.Fatalf("secret %q leaked in %q", secret, got)
		}
	}
	if !strings.Contains(got, "https://example.test") {
		t.Fatalf("non-secret argument was removed: %q", got)
	}

	pceAdd := strings.Join(RedactArguments([]string{"pce-add", "--api-key", "--api-user", "api_123", "--api-secret", "hidden"}), " ")
	if !strings.Contains(pceAdd, "--api-key --api-user api_123") {
		t.Fatalf("pce-add API-key mode was mistaken for a secret value: %q", pceAdd)
	}
	if strings.Contains(pceAdd, "hidden") {
		t.Fatalf("pce-add API secret leaked in %q", pceAdd)
	}
}

func TestCollectArtifactsSupportsUnicode(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "résultat Ω.csv")
	if err := os.WriteFile(path, []byte("a,b\n1,2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	artifacts, err := collectArtifacts(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 1 || artifacts[0].Name != filepath.Base(path) {
		t.Fatalf("unexpected artifacts: %#v", artifacts)
	}
}

func count(values []string, expected string) int {
	total := 0
	for _, value := range values {
		if value == expected {
			total++
		}
	}
	return total
}

func valueAfter(values []string, flag string) string {
	for index := 0; index+1 < len(values); index++ {
		if values[index] == flag {
			return values[index+1]
		}
	}
	return ""
}
