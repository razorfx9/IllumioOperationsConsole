package gui

import (
	"testing"

	workloadercmd "github.com/razorfx9/IllumioOperationsConsole/cmd"
)

func TestCatalogCoversEveryRegisteredCommand(t *testing.T) {
	catalog := BuildCatalog(workloadercmd.RootCmd)
	want := len(workloadercmd.RootCmd.Commands())
	if len(catalog) != want {
		t.Fatalf("catalog contains %d commands; root has %d", len(catalog), want)
	}
	seen := map[string]bool{}
	for _, command := range catalog {
		if seen[command.Name] {
			t.Fatalf("duplicate command %q", command.Name)
		}
		seen[command.Name] = true
		if command.Category == "" || command.Title == "" || command.Short == "" {
			t.Errorf("command %q is missing presentation metadata", command.Name)
		}
		for _, field := range command.Fields {
			if field.Name == "api-secret" && (!field.Sensitive || field.Type != "secret") {
				t.Errorf("api-secret is not classified as sensitive: %#v", field)
			}
		}
	}
	for _, expected := range []string{"pce-add", "wkld-import", "traffic", "netscaler-sync", "extract"} {
		if !seen[expected] {
			t.Errorf("registered command %q is absent", expected)
		}
	}
}

func TestCloudCommandsDeclarePrerequisites(t *testing.T) {
	catalog := BuildCatalog(workloadercmd.RootCmd)
	want := map[string]string{"aws-label": "aws", "azure-label": "az", "azure-network": "az", "gcp-label": "gcloud"}
	for _, command := range catalog {
		if expected, ok := want[command.Name]; ok && command.Prerequisite != expected {
			t.Errorf("%s prerequisite = %q, want %q", command.Name, command.Prerequisite, expected)
		}
	}
}

func TestConnectionCommandsHavePresentationRequirements(t *testing.T) {
	catalog := BuildCatalog(workloadercmd.RootCmd)
	want := map[string]map[string]bool{
		"pce-add":    {"name": true, "fqdn": true, "port": true},
		"tenant-add": {"name": true, "tenant-id": true, "client-id": true, "client-secret": true},
	}
	for _, command := range catalog {
		required, ok := want[command.Name]
		if !ok {
			continue
		}
		for _, field := range command.Fields {
			if required[field.Name] {
				if !field.Required {
					t.Errorf("%s --%s must be required in the GUI", command.Name, field.Name)
				}
				delete(required, field.Name)
			}
		}
		for missing := range required {
			t.Errorf("%s is missing field %s", command.Name, missing)
		}
	}
}

func TestPCEAddAPIKeyIsBooleanModeAndPortDefaultsTo8443(t *testing.T) {
	catalog := BuildCatalog(workloadercmd.RootCmd)
	foundMode := false
	foundPort := false
	for _, command := range catalog {
		if command.Name != "pce-add" {
			continue
		}
		for _, field := range command.Fields {
			switch field.Name {
			case "api-key":
				foundMode = true
				if field.Type != "boolean" || field.Sensitive {
					t.Fatalf("pce-add --api-key must be a non-secret mode switch: %#v", field)
				}
			case "port":
				foundPort = true
				if !field.Required || stringValue(field.Default) != "8443" {
					t.Fatalf("pce-add --port must be required and default to 8443: %#v", field)
				}
			}
		}
	}
	if !foundMode || !foundPort {
		t.Fatalf("pce-add fields missing: api-key=%t port=%t", foundMode, foundPort)
	}
}
