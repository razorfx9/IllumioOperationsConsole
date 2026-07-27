package gui

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/razorfx9/IllumioOperationsConsole/monitoring"
)

func TestCredentialResolverAndMonitoringWebhookVault(t *testing.T) {
	paths, err := NewPortablePathsAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	storage := NewStorage(paths)
	if err := storage.SavePCE(ProfileRequest{
		Profile: PCEProfile{Name: "secure", FQDN: "pce.example.test", Port: 8443, Org: 7, Proxy: "http://proxy.example.test:8080", DisableTLS: true, IsDefault: true},
		APIUser: "api_secure", APIKey: "secret-api-key",
	}); err != nil {
		t.Fatal(err)
	}
	credentials, err := storage.ResolvePCECredentials("SECURE")
	if err != nil {
		t.Fatal(err)
	}
	if credentials.APIUser != "api_secure" || credentials.APISecret != "secret-api-key" || credentials.Org != 7 || !credentials.DisableTLS || credentials.Proxy == "" {
		t.Fatalf("credential mapping lost profile fields: %#v", credentials)
	}
	if err := storage.SaveMonitoringSecrets("secure", monitoring.SecretSettings{WebhookURL: "https://hooks.example.test/private-token"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{paths.ConfigFile, paths.SettingsFile} {
		content, readErr := os.ReadFile(path)
		if readErr != nil && !os.IsNotExist(readErr) {
			t.Fatal(readErr)
		}
		if containsBytes(content, []byte("private-token")) || containsBytes(content, []byte("secret-api-key")) {
			t.Fatalf("plaintext secret found in %s", path)
		}
	}
	secrets, err := storage.LoadMonitoringSecrets("SECURE")
	if err != nil || secrets.WebhookURL != "https://hooks.example.test/private-token" {
		t.Fatalf("monitoring secret round trip failed: %#v, %v", secrets, err)
	}
}

func TestPortableStorageEncryptsSecretsAndSanitizesConfig(t *testing.T) {
	paths, err := NewPortablePathsAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	storage := NewStorage(paths)
	err = storage.SavePCE(ProfileRequest{
		Profile: PCEProfile{Name: "lab", FQDN: "pce.example.test", Port: 8443, Org: 1, IsDefault: true},
		APIUser: "api_1", APIKey: "super-secret-api-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(paths.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	if containsBytes(config, []byte("super-secret-api-key")) {
		t.Fatal("plaintext API key was written to pce.yaml")
	}
	vaultFile, err := os.ReadFile(paths.VaultFile)
	if err != nil {
		t.Fatal(err)
	}
	if containsBytes(vaultFile, []byte("super-secret-api-key")) {
		t.Fatal("plaintext API key was written to vault.dat")
	}
	vault, err := LoadVault(paths.VaultFile)
	if err != nil {
		t.Fatal(err)
	}
	if vault.PCE["lab"].Key != "super-secret-api-key" {
		t.Fatalf("vault round trip failed: %#v", vault.PCE["lab"])
	}
}

func TestImportConfigDoesNotModifySource(t *testing.T) {
	paths, err := NewPortablePathsAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "pce.yaml")
	original := []byte("default_pce_name: lab\nlab:\n  fqdn: pce.example.test\n  port: 8443\n  org: 1\n  user: api_1\n  key: import-secret\n")
	if err := os.WriteFile(source, original, 0600); err != nil {
		t.Fatal(err)
	}
	storage := NewStorage(paths)
	if err := storage.ImportConfig(source); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(source)
	if string(after) != string(original) {
		t.Fatal("source pce.yaml was modified")
	}
	portable, _ := os.ReadFile(paths.ConfigFile)
	if containsBytes(portable, []byte("import-secret")) {
		t.Fatal("imported secret was not removed from portable pce.yaml")
	}
	vault, err := LoadVault(paths.VaultFile)
	if err != nil || vault.PCE["lab"].Key != "import-secret" {
		t.Fatalf("imported secret missing from vault: %#v, %v", vault.PCE["lab"], err)
	}
}

func TestRejectUNCPath(t *testing.T) {
	if !isNetworkPath(`\\server\share\Workloader`) {
		t.Fatal("UNC path was not detected")
	}
}

func TestValidatePinnedRuntime(t *testing.T) {
	root := t.TempDir()
	runtimeDir := filepath.Join(root, "runtime", "WebView2")
	if err := os.MkdirAll(runtimeDir, 0700); err != nil {
		t.Fatal(err)
	}
	executable := []byte("signed-runtime-fixture")
	digest := sha256.Sum256(executable)
	manifest := fmt.Sprintf(`{"webView2":{"version":"150.0.4078.99","executableSha256":"%x"}}`, digest)
	if err := os.WriteFile(filepath.Join(root, "portable.manifest.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "150.0.4078.99.manifest"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "msedgewebview2.exe"), executable, 0600); err != nil {
		t.Fatal(err)
	}
	paths, err := NewPortablePathsAt(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := paths.ValidateRuntime(); err != nil {
		t.Fatalf("valid runtime rejected: %v", err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "msedgewebview2.exe"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := paths.ValidateRuntime(); err == nil {
		t.Fatal("tampered runtime should fail validation")
	}
}

func containsBytes(haystack, needle []byte) bool {
	for index := 0; index+len(needle) <= len(haystack); index++ {
		match := true
		for offset := range needle {
			if haystack[index+offset] != needle[offset] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
