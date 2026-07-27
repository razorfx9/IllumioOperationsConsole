package utils

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
)

const AmberSecretsEnv = "WORKLOADER_AMBER_SECRETS"

type AmberPCESecret struct {
	User string `json:"user,omitempty"`
	Key  string `json:"key,omitempty"`
	Org  int    `json:"org,omitempty"`
}

type AmberTenantSecret struct {
	ClientSecret string `json:"clientSecret,omitempty"`
}

type AmberMonitoringSecret struct {
	WebhookURL             string `json:"webhookUrl,omitempty"`
	DailySummaryWebhookURL string `json:"dailySummaryWebhookUrl,omitempty"`
}

type AmberSecrets struct {
	PCE         map[string]AmberPCESecret        `json:"pce"`
	Tenant      map[string]AmberTenantSecret     `json:"tenant"`
	Monitoring  map[string]AmberMonitoringSecret `json:"monitoring,omitempty"`
	SecretFlags map[string]string                `json:"secretFlags,omitempty"`
}

func LoadAmberSecrets() AmberSecrets {
	result := AmberSecrets{
		PCE: map[string]AmberPCESecret{}, Tenant: map[string]AmberTenantSecret{}, Monitoring: map[string]AmberMonitoringSecret{}, SecretFlags: map[string]string{},
	}
	encoded := os.Getenv(AmberSecretsEnv)
	if encoded == "" {
		return result
	}
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return result
	}
	_ = json.Unmarshal(content, &result)
	return result
}

func LookupAmberPCE(name string) (AmberPCESecret, bool) {
	secrets := LoadAmberSecrets()
	if secret, ok := secrets.PCE[name]; ok {
		return secret, true
	}
	for candidate, secret := range secrets.PCE {
		if strings.EqualFold(candidate, name) {
			return secret, true
		}
	}
	return AmberPCESecret{}, false
}

func LookupAmberTenant(name string) (AmberTenantSecret, bool) {
	secrets := LoadAmberSecrets()
	if secret, ok := secrets.Tenant[name]; ok {
		return secret, true
	}
	for candidate, secret := range secrets.Tenant {
		if strings.EqualFold(candidate, name) {
			return secret, true
		}
	}
	return AmberTenantSecret{}, false
}
