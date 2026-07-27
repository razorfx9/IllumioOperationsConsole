package gui

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"

	"github.com/razorfx9/IllumioOperationsConsole/utils"
	"github.com/spf13/cobra"
)

const secretFlagsEnv = "WORKLOADER_AMBER_SECRET_FLAGS"

// ApplyWorkerSecrets sets sensitive Cobra flags without placing their values in
// argv. This keeps secrets out of process listings and Workloader command logs.
func ApplyWorkerSecrets(root *cobra.Command) {
	encoded := os.Getenv(secretFlagsEnv)
	if encoded == "" || len(os.Args) < 2 {
		return
	}
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return
	}
	values := map[string]string{}
	if json.Unmarshal(content, &values) != nil {
		return
	}
	command, _, err := root.Find(os.Args[1:])
	if err != nil || command == nil {
		return
	}
	for name, value := range values {
		flag := command.Flags().Lookup(name)
		if flag == nil {
			flag = command.InheritedFlags().Lookup(name)
		}
		if flag == nil {
			continue
		}
		_ = flag.Value.Set(value)
		flag.Changed = true
	}
	_ = os.Unsetenv(secretFlagsEnv)
	// The profile/tenant vault payload remains available to utility lookup
	// functions for the duration of the isolated worker only.
	_ = utils.AmberSecretsEnv
}

func RedactArguments(arguments []string) []string {
	redacted := append([]string(nil), arguments...)
	command := ""
	if len(redacted) > 0 {
		command = redacted[0]
	}
	for index := 0; index < len(redacted); index++ {
		name := strings.TrimLeft(strings.SplitN(redacted[index], "=", 2)[0], "-")
		if !isSensitiveRequestFlag(command, name) {
			continue
		}
		if strings.Contains(redacted[index], "=") {
			redacted[index] = strings.SplitN(redacted[index], "=", 2)[0] + "=<redacted>"
		} else if index+1 < len(redacted) {
			redacted[index+1] = "<redacted>"
			index++
		}
	}
	return redacted
}

func isSensitiveName(name string) bool {
	name = strings.ToLower(name)
	return sensitiveFlags[name] || strings.Contains(name, "password") || strings.Contains(name, "secret") || strings.Contains(name, "token") || strings.HasSuffix(name, "-key")
}
