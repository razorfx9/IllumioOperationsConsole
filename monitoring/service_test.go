package monitoring

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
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

func TestRulesMetricsEnabledByDefaultAndMigratedFromV1(t *testing.T) {
	if !defaultSettings().RulesMetricsEnabled {
		t.Fatal("new profiles must collect rule-set metrics by default")
	}
	service, err := NewService(t.TempDir(), testResolver(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Shutdown)
	legacy := defaultSettings()
	legacy.SchemaVersion = 1
	legacy.RulesMetricsEnabled = false
	if err := service.saveProfileSettings("lab", legacy); err != nil {
		t.Fatal(err)
	}
	migrated, err := service.loadProfileSettings("lab")
	if err != nil {
		t.Fatal(err)
	}
	if migrated.SchemaVersion != monitoringSettingsSchemaVersion || !migrated.RulesMetricsEnabled {
		t.Fatalf("legacy policy settings were not migrated: %#v", migrated)
	}
}

func TestCollectorOwnCleanupIsNotTreatedAsExternalCancellation(t *testing.T) {
	cycleContext, cancel := context.WithCancel(context.Background())
	if finishCollectionContext(cycleContext, cancel) {
		t.Fatal("a successful collection was mistaken for an externally cancelled cycle")
	}
	if cycleContext.Err() == nil {
		t.Fatal("collection context was not cleaned up")
	}

	externalContext, externalCancel := context.WithCancel(context.Background())
	externalCancel()
	if !finishCollectionContext(externalContext, externalCancel) {
		t.Fatal("an externally cancelled collection was not detected")
	}
}

func TestInventoryWorkloadFieldsAndRulesetScopeAssociations(t *testing.T) {
	app := "/orgs/1/labels/app"
	env := "/orgs/1/labels/env"
	group := "/orgs/1/sec_policy/active/label_groups/prod"
	groupRows := []map[string]interface{}{{
		"href":   group,
		"labels": []interface{}{map[string]interface{}{"href": env}},
	}}
	ruleSets := []map[string]interface{}{
		{"name": "Application scope", "scopes": []interface{}{[]interface{}{map[string]interface{}{"label": map[string]interface{}{"href": app}}}}},
		{"name": "Production group", "scopes": []interface{}{[]interface{}{map[string]interface{}{"label_group": map[string]interface{}{"href": group}}}}},
		{"name": "Other scope", "scopes": []interface{}{[]interface{}{map[string]interface{}{"label": map[string]interface{}{"href": "/orgs/1/labels/other"}}}}},
	}
	rows := []map[string]interface{}{{
		"href": "/orgs/1/workloads/1", "name": "payments-api", "hostname": "payments-01",
		"managed": true, "created_at": "2025-01-01T00:00:00Z", "os_detail": "Windows Server 2022",
		"agent":      map[string]interface{}{"status": map[string]interface{}{"managed_since": "2025-02-03T04:05:06Z"}, "config": map[string]interface{}{"mode": "full"}},
		"labels":     []interface{}{map[string]interface{}{"href": app, "key": "app", "value": "Payments"}, map[string]interface{}{"href": env, "key": "env", "value": "Production"}},
		"interfaces": []interface{}{map[string]interface{}{"address": "10.20.30.40"}, map[string]interface{}{"address": "10.20.30.41"}},
	}}
	workloads := inventoryWorkloads(rows, ruleSets, buildLabelGroupIndex(groupRows))
	if len(workloads) != 1 {
		t.Fatalf("workload count = %d", len(workloads))
	}
	workload := workloads[0]
	if workload.Hostname != "payments-01" || workload.OS != "Windows Server 2022" || !workload.Managed {
		t.Fatalf("unexpected workload identity: %#v", workload)
	}
	if workload.LifecycleKind != "paired" || workload.LifecycleAt != "2025-02-03T04:05:06Z" {
		t.Fatalf("unexpected paired lifecycle: %#v", workload)
	}
	if workload.RulesetCount != 2 || strings.Join(workload.RulesetNames, ",") != "Application scope,Production group" {
		t.Fatalf("unexpected rule-set association: %#v", workload.RulesetNames)
	}
	if strings.Join(workload.IPAddresses, ",") != "10.20.30.40,10.20.30.41" {
		t.Fatalf("unexpected addresses: %#v", workload.IPAddresses)
	}
}

func TestFetchCompleteCollectionUsesAsyncWithoutSkip(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Has("skip") {
			t.Errorf("unsupported skip query was sent: %s", request.URL.RawQuery)
		}
		switch request.URL.Path {
		case "/objects":
			if request.Header.Get("Prefer") == "respond-async" {
				writer.Header().Set("Location", server.URL+"/jobs/1")
				writer.WriteHeader(http.StatusAccepted)
				return
			}
			rows := make([]map[string]interface{}, inventoryPageSize)
			for index := range rows {
				rows[index] = map[string]interface{}{"href": fmt.Sprintf("/objects/%d", index)}
			}
			_ = json.NewEncoder(writer).Encode(rows)
		case "/jobs/1":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{"status": "done", "result": map[string]interface{}{"href": server.URL + "/data/1"}})
		case "/data/1":
			rows := make([]map[string]interface{}, inventoryPageSize+2)
			for index := range rows {
				rows[index] = map[string]interface{}{"href": fmt.Sprintf("/objects/%d", index)}
			}
			_ = json.NewEncoder(writer).Encode(rows)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	oldClient := httpClient
	oldLimiter := apiRateLimiter
	configMutex.Lock()
	oldConfig := config
	config.PCEURL = server.URL
	config.APIKey = "api_test"
	config.APISecret = "secret_test"
	configMutex.Unlock()
	httpClient = server.Client()
	apiRateLimiter = newAPIRateController(5000, minimumAPIRPMOnThrottle, defaultAPIBurst)
	setAPIRequestContext(context.Background())
	t.Cleanup(func() {
		httpClient = oldClient
		apiRateLimiter = oldLimiter
		configMutex.Lock()
		config = oldConfig
		configMutex.Unlock()
		setAPIRequestContext(context.Background())
	})

	rows, err := fetchCompleteCollection(server.URL + "/objects")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != inventoryPageSize+2 {
		t.Fatalf("complete async collection count = %d", len(rows))
	}
}
