package utils

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/spf13/viper"
)

func TestGetTargetPCEV2HydratesPortableVaultCredentials(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.Set("target_pce", "snc01")
	viper.Set("snc01.fqdn", "snc01.illumio.xyz")
	viper.Set("snc01.port", 8443)
	// Portable pce.yaml deliberately contains no plaintext API key.
	viper.Set("snc01.user", "api_11c3ce55ec54dacd1")
	viper.Set("snc01.key", "")
	viper.Set("snc01.org", 1)

	vault := AmberSecrets{
		PCE: map[string]AmberPCESecret{
			"snc01": {User: "api_11c3ce55ec54dacd1", Key: "vault-api-secret", Org: 1},
		},
		Tenant:      map[string]AmberTenantSecret{},
		SecretFlags: map[string]string{},
	}
	payload, err := json.Marshal(vault)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(AmberSecretsEnv, base64.StdEncoding.EncodeToString(payload))

	pce, err := GetTargetPCEV2(false)
	if err != nil {
		t.Fatalf("v2 PCE loader rejected vaulted credentials: %v", err)
	}
	if pce.User != "api_11c3ce55ec54dacd1" || pce.Key != "vault-api-secret" || pce.Org != 1 {
		t.Fatalf("v2 PCE loader did not hydrate the portable vault: user=%q key-present=%t org=%d", pce.User, pce.Key != "", pce.Org)
	}
}
