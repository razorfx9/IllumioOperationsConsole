package gui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/razorfx9/IllumioOperationsConsole/monitoring"
	"github.com/razorfx9/IllumioOperationsConsole/utils"
	"gopkg.in/yaml.v3"
)

type PortablePaths struct {
	RootDir         string `json:"rootDir"`
	DataDir         string `json:"dataDir"`
	ConfigDir       string `json:"configDir"`
	ConfigFile      string `json:"configFile"`
	VaultFile       string `json:"vaultFile"`
	SettingsFile    string `json:"settingsFile"`
	LogsDir         string `json:"logsDir"`
	RunsDir         string `json:"runsDir"`
	WebViewDataDir  string `json:"webViewDataDir"`
	RuntimeDir      string `json:"runtimeDir"`
	PortableRelease bool   `json:"portableRelease"`
}

func NewPortablePaths() (PortablePaths, error) {
	executable, err := os.Executable()
	if err != nil {
		return PortablePaths{}, err
	}
	root, err := filepath.Abs(filepath.Dir(executable))
	if err != nil {
		return PortablePaths{}, err
	}
	return NewPortablePathsAt(root)
}

func NewPortablePathsAt(root string) (PortablePaths, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return PortablePaths{}, err
	}
	if isNetworkPath(root) {
		return PortablePaths{}, errors.New("Illumio Operations Console cannot run from a UNC or network path; extract it to a writable local folder")
	}
	dataDir := filepath.Join(root, "data")
	paths := PortablePaths{
		RootDir:         root,
		DataDir:         dataDir,
		ConfigDir:       filepath.Join(dataDir, "config"),
		ConfigFile:      filepath.Join(dataDir, "config", "pce.yaml"),
		VaultFile:       filepath.Join(dataDir, "vault.dat"),
		SettingsFile:    filepath.Join(dataDir, "settings.json"),
		LogsDir:         filepath.Join(dataDir, "logs"),
		RunsDir:         filepath.Join(dataDir, "runs"),
		WebViewDataDir:  filepath.Join(dataDir, "webview2"),
		RuntimeDir:      filepath.Join(root, "runtime", "WebView2"),
		PortableRelease: fileExists(filepath.Join(root, "portable.manifest.json")),
	}
	for _, directory := range []string{paths.DataDir, paths.ConfigDir, paths.LogsDir, paths.RunsDir, paths.WebViewDataDir} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			return PortablePaths{}, fmt.Errorf("create portable data directory %s: %w", directory, err)
		}
	}
	probe := filepath.Join(paths.DataDir, ".write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0600); err != nil {
		return PortablePaths{}, fmt.Errorf("the application folder is not writable: %w", err)
	}
	_ = os.Remove(probe)
	if !fileExists(paths.ConfigFile) {
		if err := os.WriteFile(paths.ConfigFile, []byte("{}\n"), 0600); err != nil {
			return PortablePaths{}, err
		}
	}
	return paths, nil
}

func (p PortablePaths) RuntimeReady() bool {
	return fileExists(filepath.Join(p.RuntimeDir, "msedgewebview2.exe"))
}

type portableManifest struct {
	WebView2 struct {
		Version          string `json:"version"`
		ExecutableSHA256 string `json:"executableSha256"`
	} `json:"webView2"`
}

func (p PortablePaths) ValidateRuntime() error {
	if !p.PortableRelease {
		return nil
	}
	manifestContent, err := os.ReadFile(filepath.Join(p.RootDir, "portable.manifest.json"))
	if err != nil {
		return fmt.Errorf("read portable manifest: %w", err)
	}
	var manifest portableManifest
	if err := json.Unmarshal(manifestContent, &manifest); err != nil {
		return fmt.Errorf("parse portable manifest: %w", err)
	}
	version := strings.TrimSpace(manifest.WebView2.Version)
	expectedHash := strings.ToUpper(strings.TrimSpace(manifest.WebView2.ExecutableSHA256))
	if version == "" || len(expectedHash) != 64 {
		return errors.New("portable manifest is missing the pinned WebView2 version or executable checksum")
	}
	if !fileExists(filepath.Join(p.RuntimeDir, version+".manifest")) {
		return fmt.Errorf("the bundled WebView2 runtime does not match pinned version %s", version)
	}
	executable := filepath.Join(p.RuntimeDir, "msedgewebview2.exe")
	content, err := os.ReadFile(executable)
	if err != nil {
		return fmt.Errorf("read bundled WebView2 executable: %w", err)
	}
	digest := sha256.Sum256(content)
	actualHash := strings.ToUpper(hex.EncodeToString(digest[:]))
	if actualHash != expectedHash {
		return fmt.Errorf("bundled WebView2 runtime checksum mismatch: expected %s, got %s", expectedHash, actualHash)
	}
	return nil
}

func isNetworkPath(path string) bool {
	clean := filepath.Clean(path)
	return strings.HasPrefix(clean, `\\`) || strings.HasPrefix(strings.ToLower(clean), `//`)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

type Storage struct {
	paths PortablePaths
}

func NewStorage(paths PortablePaths) *Storage {
	return &Storage{paths: paths}
}

func (s *Storage) LoadSettings() (AppSettings, error) {
	settings := AppSettings{Favorites: []string{}, RecentCommands: []string{}, ActiveModule: "workloader"}
	content, err := os.ReadFile(s.paths.SettingsFile)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	if err := json.Unmarshal(content, &settings); err != nil {
		return settings, fmt.Errorf("parse settings: %w", err)
	}
	if settings.ActiveModule != "monitoring" {
		settings.ActiveModule = "workloader"
	}
	return settings, nil
}

func (s *Storage) SaveSettings(settings AppSettings) error {
	if settings.ActiveModule != "monitoring" {
		settings.ActiveModule = "workloader"
	}
	if len(settings.RecentCommands) > 12 {
		settings.RecentCommands = settings.RecentCommands[:12]
	}
	content, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.paths.SettingsFile, append(content, '\n'), 0600)
}

func (s *Storage) Profiles() ([]PCEProfile, []TenantProfile, error) {
	config, err := s.loadConfig()
	if err != nil {
		return nil, nil, err
	}
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return nil, nil, err
	}
	defaultPCE, _ := config["default_pce_name"].(string)
	pces := []PCEProfile{}
	tenants := []TenantProfile{}
	for name, raw := range config {
		entry, ok := stringMap(raw)
		if !ok {
			continue
		}
		if fqdn := stringValue(entry["fqdn"]); fqdn != "" {
			_, hasSecret := vault.PCE[name]
			pces = append(pces, PCEProfile{
				Name: name, FQDN: fqdn, Port: intValue(entry["port"]), Org: intValue(entry["org"]), User: stringValue(entry["user"]),
				Proxy: stringValue(entry["proxy"]), DisableTLS: boolValue(firstValue(entry, "disableTLSChecking", "disabletlschecking")),
				IsDefault: name == defaultPCE, HasSecret: hasSecret && vault.PCE[name].Key != "",
			})
		}
		if tenantID := stringValue(entry["tenant_id"]); tenantID != "" {
			_, hasSecret := vault.Tenant[name]
			tenants = append(tenants, TenantProfile{Name: name, TenantID: tenantID, ClientID: stringValue(entry["client_id"]), HasSecret: hasSecret && vault.Tenant[name].ClientSecret != ""})
		}
	}
	sort.Slice(pces, func(i, j int) bool { return pces[i].Name < pces[j].Name })
	sort.Slice(tenants, func(i, j int) bool { return tenants[i].Name < tenants[j].Name })
	return pces, tenants, nil
}

func (s *Storage) DefaultPCEProfile() (string, error) {
	config, err := s.loadConfig()
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(stringValue(config["default_pce_name"]))
	if name != "" {
		return name, nil
	}
	profiles, _, err := s.Profiles()
	if err != nil || len(profiles) == 0 {
		return "", err
	}
	return profiles[0].Name, nil
}

func (s *Storage) ResolvePCECredentials(name string) (monitoring.Credentials, error) {
	requested := strings.TrimSpace(name)
	if requested == "" {
		return monitoring.Credentials{}, errors.New("select a PCE profile")
	}
	config, err := s.loadConfig()
	if err != nil {
		return monitoring.Credentials{}, err
	}
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return monitoring.Credentials{}, err
	}
	actualName := ""
	var entry map[string]any
	for candidate, raw := range config {
		if !strings.EqualFold(candidate, requested) {
			continue
		}
		if parsed, ok := stringMap(raw); ok && stringValue(parsed["fqdn"]) != "" {
			actualName = candidate
			entry = parsed
			break
		}
	}
	if actualName == "" {
		return monitoring.Credentials{}, fmt.Errorf("PCE profile %q was not found", requested)
	}
	secret, ok := vault.PCE[actualName]
	if !ok {
		for candidate, value := range vault.PCE {
			if strings.EqualFold(candidate, actualName) {
				secret, ok = value, true
				break
			}
		}
	}
	if !ok || strings.TrimSpace(secret.Key) == "" {
		return monitoring.Credentials{}, fmt.Errorf("PCE profile %q needs a vaulted API secret", actualName)
	}
	user := strings.TrimSpace(stringValue(entry["user"]))
	if user == "" {
		user = strings.TrimSpace(secret.User)
	}
	if user == "" {
		return monitoring.Credentials{}, fmt.Errorf("PCE profile %q needs an API user", actualName)
	}
	org := intValue(entry["org"])
	if org <= 0 {
		org = secret.Org
	}
	return monitoring.Credentials{
		ProfileName: actualName, FQDN: stringValue(entry["fqdn"]), Port: intValue(entry["port"]), Org: org,
		APIUser: user, APISecret: secret.Key, Proxy: stringValue(entry["proxy"]),
		DisableTLS: boolValue(firstValue(entry, "disableTLSChecking", "disabletlschecking")),
	}, nil
}

func (s *Storage) LoadMonitoringSecrets(name string) (monitoring.SecretSettings, error) {
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return monitoring.SecretSettings{}, err
	}
	for candidate, secret := range vault.Monitoring {
		if strings.EqualFold(candidate, strings.TrimSpace(name)) {
			return monitoring.SecretSettings{WebhookURL: secret.WebhookURL, DailySummaryWebhookURL: secret.DailySummaryWebhookURL}, nil
		}
	}
	return monitoring.SecretSettings{}, nil
}

func (s *Storage) SaveMonitoringSecrets(name string, secrets monitoring.SecretSettings) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("monitoring profile name is required")
	}
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return err
	}
	if vault.Monitoring == nil {
		vault.Monitoring = map[string]utils.AmberMonitoringSecret{}
	}
	if secrets.WebhookURL == "" && secrets.DailySummaryWebhookURL == "" {
		delete(vault.Monitoring, name)
	} else {
		vault.Monitoring[name] = utils.AmberMonitoringSecret{WebhookURL: secrets.WebhookURL, DailySummaryWebhookURL: secrets.DailySummaryWebhookURL}
	}
	return SaveVault(s.paths.VaultFile, vault)
}

func (s *Storage) SavePCE(request ProfileRequest) error {
	name := strings.TrimSpace(request.Profile.Name)
	if name == "" || strings.ContainsAny(name, ". \\/") {
		return errors.New("PCE name is required and cannot contain spaces, periods, or slashes")
	}
	if strings.TrimSpace(request.Profile.FQDN) == "" || request.Profile.Port <= 0 || request.Profile.Org <= 0 {
		return errors.New("FQDN, port, and organization are required")
	}
	config, err := s.loadConfig()
	if err != nil {
		return err
	}
	config[name] = map[string]any{
		"fqdn": request.Profile.FQDN, "port": request.Profile.Port, "org": request.Profile.Org, "user": request.APIUser,
		"key": "", "disableTLSChecking": request.Profile.DisableTLS, "proxy": request.Profile.Proxy,
	}
	if request.Profile.IsDefault || stringValue(config["default_pce_name"]) == "" {
		config["default_pce_name"] = name
	}
	if err := s.saveConfig(config); err != nil {
		return err
	}
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return err
	}
	if request.APIKey != "" {
		vault.PCE[name] = utils.AmberPCESecret{User: request.APIUser, Key: request.APIKey, Org: request.Profile.Org}
	}
	return SaveVault(s.paths.VaultFile, vault)
}

func (s *Storage) SaveTenant(request TenantRequest) error {
	name := strings.TrimSpace(request.Profile.Name)
	if name == "" || request.Profile.TenantID == "" {
		return errors.New("tenant name and tenant ID are required")
	}
	config, err := s.loadConfig()
	if err != nil {
		return err
	}
	config[name] = map[string]any{"tenant_id": request.Profile.TenantID, "client_id": request.Profile.ClientID, "client_secret": ""}
	if err := s.saveConfig(config); err != nil {
		return err
	}
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return err
	}
	if request.ClientSecret != "" {
		vault.Tenant[name] = utils.AmberTenantSecret{ClientSecret: request.ClientSecret}
	}
	return SaveVault(s.paths.VaultFile, vault)
}

func (s *Storage) RemoveProfile(name string) error {
	config, err := s.loadConfig()
	if err != nil {
		return err
	}
	delete(config, name)
	if stringValue(config["default_pce_name"]) == name {
		delete(config, "default_pce_name")
	}
	if err := s.saveConfig(config); err != nil {
		return err
	}
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return err
	}
	delete(vault.PCE, name)
	delete(vault.Tenant, name)
	delete(vault.Monitoring, name)
	return SaveVault(s.paths.VaultFile, vault)
}

func (s *Storage) ImportConfig(source string) error {
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	var imported map[string]any
	if err := yaml.Unmarshal(content, &imported); err != nil {
		return fmt.Errorf("parse imported pce.yaml: %w", err)
	}
	current, err := s.loadConfig()
	if err != nil {
		return err
	}
	vault, err := LoadVault(s.paths.VaultFile)
	if err != nil {
		return err
	}
	for name, raw := range imported {
		entry, ok := stringMap(raw)
		if !ok {
			current[name] = raw
			continue
		}
		if stringValue(entry["fqdn"]) != "" {
			secret := utils.AmberPCESecret{User: stringValue(entry["user"]), Key: stringValue(entry["key"]), Org: intValue(entry["org"])}
			if secret.Key != "" {
				vault.PCE[name] = secret
			}
			entry["key"] = ""
		}
		if stringValue(entry["tenant_id"]) != "" {
			secret := stringValue(entry["client_secret"])
			if secret != "" {
				vault.Tenant[name] = utils.AmberTenantSecret{ClientSecret: secret}
			}
			entry["client_secret"] = ""
		}
		current[name] = entry
	}
	if err := s.saveConfig(current); err != nil {
		return err
	}
	return SaveVault(s.paths.VaultFile, vault)
}

func (s *Storage) loadConfig() (map[string]any, error) {
	content, err := os.ReadFile(s.paths.ConfigFile)
	if err != nil {
		return nil, err
	}
	config := map[string]any{}
	if len(strings.TrimSpace(string(content))) == 0 {
		return config, nil
	}
	if err := yaml.Unmarshal(content, &config); err != nil {
		return nil, fmt.Errorf("parse portable pce.yaml: %w", err)
	}
	return config, nil
}

func (s *Storage) saveConfig(config map[string]any) error {
	content, err := yaml.Marshal(config)
	if err != nil {
		return err
	}
	return atomicWrite(s.paths.ConfigFile, content, 0600)
}

func atomicWrite(path string, content []byte, mode os.FileMode) error {
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, mode); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

func stringMap(value any) (map[string]any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		return typed, true
	case map[any]any:
		result := make(map[string]any, len(typed))
		for key, value := range typed {
			result[fmt.Sprint(key)] = value
		}
		return result, true
	default:
		return nil, false
	}
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func intValue(value any) int {
	var result int
	_, _ = fmt.Sscan(fmt.Sprint(value), &result)
	return result
}

func boolValue(value any) bool {
	result, _ := strconvParseBool(fmt.Sprint(value))
	return result
}

func strconvParseBool(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off", "", "<nil>":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean %q", value)
	}
}

func firstValue(values map[string]any, names ...string) any {
	for _, name := range names {
		if value, ok := values[name]; ok {
			return value
		}
	}
	return nil
}
