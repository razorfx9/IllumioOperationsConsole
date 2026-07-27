package monitoring

import (
	"crypto/tls"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type memoryResolver struct {
	mu      sync.Mutex
	def     string
	creds   map[string]Credentials
	secrets map[string]SecretSettings
}

func (r *memoryResolver) DefaultPCEProfile() (string, error) { return r.def, nil }
func (r *memoryResolver) ResolvePCECredentials(name string) (Credentials, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for candidate, credentials := range r.creds {
		if strings.EqualFold(candidate, name) {
			return credentials, nil
		}
	}
	return Credentials{}, os.ErrNotExist
}
func (r *memoryResolver) LoadMonitoringSecrets(name string) (SecretSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.secrets[name], nil
}
func (r *memoryResolver) SaveMonitoringSecrets(name string, secrets SecretSettings) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.secrets[name] = secrets
	return nil
}

func testResolver() *memoryResolver {
	return &memoryResolver{
		def: "lab",
		creds: map[string]Credentials{
			"lab": {ProfileName: "lab", FQDN: "pce.example.test", Port: 8443, Org: 1, APIUser: "api_lab", APISecret: "api-secret-lab"},
			"dr":  {ProfileName: "dr", FQDN: "https://dr.example.test", Port: 9443, Org: 2, APIUser: "api_dr", APISecret: "api-secret-dr"},
		},
		secrets: map[string]SecretSettings{},
	}
}

func TestBuildPCEURLAndHTTPTransport(t *testing.T) {
	credentials := Credentials{FQDN: "pce.example.test", Port: 8443, Proxy: "http://127.0.0.1:8080", DisableTLS: true}
	got, err := buildPCEURL(credentials)
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://pce.example.test:8443" {
		t.Fatalf("PCE URL = %q", got)
	}
	client, _, _, err := newHTTPClients(credentials)
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil || !transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("profile TLS verification option was not applied")
	}
	if transport.TLSClientConfig.MinVersion != tls.VersionTLS12 || transport.Proxy == nil {
		t.Fatal("TLS minimum or profile proxy was not applied")
	}
}

func TestPerProfileSettingsIsolationAndSecretBoundary(t *testing.T) {
	dataRoot := t.TempDir()
	resolver := testResolver()
	service, err := NewService(dataRoot, resolver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Shutdown)

	settings := defaultSettings()
	secretURL := "https://hooks.example.test/services/super-secret-token"
	if err := service.SaveSettings(SettingsUpdate{Settings: settings, WebhookURL: secretURL}); err != nil {
		t.Fatal(err)
	}
	labDir := service.profileDir("lab")
	if _, err := os.Stat(filepath.Join(labDir, "settings.json")); err != nil {
		t.Fatalf("lab settings were not persisted: %v", err)
	}
	if err := service.SetProfile("dr"); err != nil {
		t.Fatal(err)
	}
	if service.profileDir("lab") == service.profileDir("dr") {
		t.Fatal("different profiles resolved to the same monitoring directory")
	}
	selection, err := os.ReadFile(filepath.Join(dataRoot, "monitoring", "selection.json"))
	if err != nil || !strings.Contains(string(selection), `"dr"`) {
		t.Fatalf("profile selection was not persisted: %s, %v", selection, err)
	}

	err = filepath.WalkDir(dataRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(content), secretURL) || strings.Contains(string(content), "api-secret-lab") {
			t.Fatalf("plaintext secret found in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolver.secrets["lab"].WebhookURL != secretURL {
		t.Fatal("webhook secret did not reach the credential vault boundary")
	}
}

func TestWorkloaderPauseOnlyMatchesActiveProfile(t *testing.T) {
	service, err := NewService(t.TempDir(), testResolver(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Shutdown)
	service.PauseForWorkloader([]string{"dr"}, true)
	if service.State().Status == "paused" {
		t.Fatal("job against a different profile paused monitoring")
	}
	service.PauseForWorkloader([]string{"lab"}, true)
	if state := service.State(); state.Status != "paused" || state.PausedReason == "" {
		t.Fatalf("matching job did not pause monitoring: %#v", state)
	}
	service.PauseForWorkloader([]string{"lab"}, false)
	if service.State().Status == "paused" {
		t.Fatal("monitoring did not resume after Workloader completion")
	}
}
