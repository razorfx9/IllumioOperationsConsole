package gui

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/razorfx9/IllumioOperationsConsole/utils"
)

func emptyVault() utils.AmberSecrets {
	return utils.AmberSecrets{
		PCE:         map[string]utils.AmberPCESecret{},
		Tenant:      map[string]utils.AmberTenantSecret{},
		Monitoring:  map[string]utils.AmberMonitoringSecret{},
		SecretFlags: map[string]string{},
	}
}

func LoadVault(path string) (utils.AmberSecrets, error) {
	vault := emptyVault()
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return vault, nil
	}
	if err != nil {
		return vault, err
	}
	plain, err := unprotectData(content)
	if err != nil {
		return vault, err
	}
	if err := json.Unmarshal(plain, &vault); err != nil {
		return vault, err
	}
	if vault.PCE == nil {
		vault.PCE = map[string]utils.AmberPCESecret{}
	}
	if vault.Tenant == nil {
		vault.Tenant = map[string]utils.AmberTenantSecret{}
	}
	if vault.Monitoring == nil {
		vault.Monitoring = map[string]utils.AmberMonitoringSecret{}
	}
	if vault.SecretFlags == nil {
		vault.SecretFlags = map[string]string{}
	}
	return vault, nil
}

func SaveVault(path string, vault utils.AmberSecrets) error {
	plain, err := json.Marshal(vault)
	if err != nil {
		return err
	}
	protected, err := protectData(plain)
	if err != nil {
		return err
	}
	return atomicWrite(path, protected, 0600)
}
