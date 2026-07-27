package gui

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var categoryCommands = map[string][]string{
	"PCE Management": {
		"pce-add", "pce-remove", "pce-list", "all-pces", "target-pces", "set-proxy", "clear-proxy", "settings", "tenant-add",
	},
	"Import / Export": {
		"wkld-export", "wkld-import", "ven-export", "ven-import", "ipl-export", "ipl-import", "ipl-replace", "label-export", "label-import",
		"label-group-export", "label-group-import", "label-dimension-export", "label-dimension-import", "svc-import", "svc-export", "ruleset-export",
		"ruleset-import", "rule-export", "rule-import", "deny-rule-export", "deny-rule-import", "cwp-export", "cwp-import", "ad-group-export",
		"ad-group-import", "permissions-export", "permissions-import", "sec-principal-export", "sec-principal-import", "pairing-profile-export",
		"virtualservice-export", "flow-import", "template-import", "template-list",
	},
	"Cloud":      {"cloud-inventory", "azure-vnet-peering-report", "azure-label", "aws-label", "gcp-label", "azure-network", "csp-iplist"},
	"Automation": {"subnet", "host-parse", "dag-sync", "vmsync", "nen-switch", "nen-acl", "container-cluster-update", "auto-deny-rules"},
	"Workload Management": {
		"wkld-cleanup", "compatibility", "upgrade", "get-pk", "unpair", "delete", "umwl-cleanup", "nic-manage", "containment-switch",
		"increase-ven-rate", "wkld-replicate", "wkld-label",
	},
	"Labels": {"labels-delete-unused"},
	"Reporting": {
		"find-fqdn", "rule-usage", "port-usage", "mislabel", "dupecheck", "appgroup-flow-summary", "traffic", "legacy-explorer", "nic-export",
		"service-finder", "process-export", "wkld-ipl-mapping", "ven-health", "unused-umwl",
	},
	"Integrations":          {"netscaler-sync"},
	"Advanced / Deprecated": {"version", "check-version", "extract", "set-default"},
}

var readOnlyCommands = stringSet(
	"pce-list", "all-pces", "target-pces", "wkld-export", "ven-export", "ipl-export", "label-export", "label-group-export",
	"label-dimension-export", "svc-export", "ruleset-export", "rule-export", "deny-rule-export", "cwp-export", "ad-group-export",
	"permissions-export", "sec-principal-export", "pairing-profile-export", "virtualservice-export", "template-list", "cloud-inventory",
	"azure-vnet-peering-report", "wkld-cleanup", "compatibility", "get-pk", "umwl-cleanup", "find-fqdn", "rule-usage", "port-usage",
	"mislabel", "dupecheck", "appgroup-flow-summary", "traffic", "legacy-explorer", "nic-export", "service-finder", "process-export",
	"wkld-ipl-mapping", "ven-health", "unused-umwl", "version", "check-version", "extract",
)

var sensitiveFlags = stringSet(
	"pwd", "password", "api-secret", "api-key", "client-secret", "cookie", "key", "netscaler-pwd", "token", "secret",
)

var advancedFlags = stringSet(
	"debug", "verbose", "continue-on-error", "ignore-href", "no-headers", "no-backup", "skip-backup", "insecure", "disable-tls-verification",
)

var flagChoices = map[string][]string{
	"out":                       {"csv", "stdout", "both"},
	"api-behavior":              {"multi", "single"},
	"skip-version-check":        {"true", "false"},
	"continue-on-error-default": {"stop", "continue"},
	"disable-tls-verification":  {"false", "true"},
}

var commandPrerequisites = map[string]string{
	"aws-label":     "aws",
	"azure-label":   "az",
	"azure-network": "az",
	"gcp-label":     "gcloud",
}

func BuildCatalog(root *cobra.Command) []CommandDescriptor {
	commands := root.Commands()
	result := make([]CommandDescriptor, 0, len(commands))
	for _, command := range commands {
		descriptor := CommandDescriptor{
			Name:         command.Name(),
			Use:          command.Use,
			Title:        title(command.Name()),
			Short:        strings.TrimSpace(command.Short),
			Long:         strings.TrimSpace(command.Long),
			Category:     categoryFor(command.Name()),
			Mutating:     !readOnlyCommands[command.Name()],
			Deprecated:   command.Deprecated != "" || command.Name() == "set-default" || strings.Contains(command.Name(), "deny-rule") || command.Name() == "legacy-explorer",
			Hidden:       command.Hidden,
			Prerequisite: commandPrerequisites[command.Name()],
		}
		if command.Name() == "all-pces" || command.Name() == "target-pces" {
			descriptor.TargetMode = "multi"
		}

		positionals := positionalFields(command.Use)
		descriptor.Fields = append(descriptor.Fields, positionals...)
		command.NonInheritedFlags().VisitAll(func(flag *pflag.Flag) {
			descriptor.Fields = append(descriptor.Fields, flagField(flag))
		})
		for _, name := range []string{"out", "debug", "verbose", "continue-on-error"} {
			if flag := root.PersistentFlags().Lookup(name); flag != nil {
				descriptor.Fields = append(descriptor.Fields, flagField(flag))
			}
		}
		descriptor.Fields = applyPresentation(command.Name(), descriptor.Fields)
		result = append(result, descriptor)
	}
	return result
}

func applyPresentation(command string, fields []FieldDescriptor) []FieldDescriptor {
	required := map[string]bool{}
	if command == "pce-add" {
		required = stringSet("name", "fqdn", "port")
	}
	if command == "tenant-add" {
		required = stringSet("name", "tenant-id", "client-id", "client-secret")
	}
	for index := range fields {
		field := &fields[index]
		if required[field.Name] {
			field.Required = true
		}
		if command == "pce-add" && field.Name == "port" && stringValue(field.Default) == "" {
			field.Default = "8443"
		}
	}
	return fields
}

func flagField(flag *pflag.Flag) FieldDescriptor {
	fieldType := flag.Value.Type()
	switch fieldType {
	case "stringSlice":
		fieldType = "string-list"
	case "int", "int32", "int64", "uint", "uint32", "uint64":
		fieldType = "number"
	case "bool":
		fieldType = "boolean"
	default:
		fieldType = "string"
	}
	nameLower := strings.ToLower(flag.Name)
	descriptionLower := strings.ToLower(flag.Usage)
	// A flag name can describe a mode rather than a credential. In particular,
	// pce-add --api-key is a boolean switch that selects existing-key auth.
	// Never turn boolean switches into secret text inputs based on their names.
	if fieldType != "boolean" && (sensitiveFlags[nameLower] || strings.Contains(nameLower, "password") || strings.Contains(nameLower, "secret") || strings.Contains(descriptionLower, "password") || strings.Contains(descriptionLower, "secret")) {
		fieldType = "secret"
	}
	if fieldType == "string" && isFileField(nameLower, descriptionLower) {
		fieldType = "file"
	}
	return FieldDescriptor{
		Name:        flag.Name,
		Shorthand:   flag.Shorthand,
		Label:       title(flag.Name),
		Description: strings.TrimSpace(flag.Usage),
		Type:        fieldType,
		Default:     parseDefault(flag.Value.Type(), flag.DefValue),
		Advanced:    advancedFlags[flag.Name],
		Sensitive:   fieldType == "secret",
		Hidden:      flag.Hidden,
		Choices:     flagChoices[flag.Name],
	}
}

func positionalFields(use string) []FieldDescriptor {
	parts := strings.Fields(use)
	if len(parts) < 2 {
		return nil
	}
	fields := make([]FieldDescriptor, 0, len(parts)-1)
	position := 0
	for _, part := range parts[1:] {
		if !strings.HasPrefix(part, "[") && !strings.HasPrefix(part, "<") {
			continue
		}
		clean := strings.Trim(part, "[]<>'\"")
		clean = strings.ReplaceAll(clean, "-", " ")
		name := strings.ReplaceAll(strings.ToLower(clean), " ", "-")
		typeName := "string"
		if isFileField(name, clean) {
			typeName = "file"
		}
		fields = append(fields, FieldDescriptor{
			Name:        "arg-" + strconv.Itoa(position),
			Label:       title(clean),
			Type:        typeName,
			Position:    position,
			Required:    !strings.Contains(strings.ToLower(clean), "optional"),
			Placeholder: clean,
		})
		position++
	}
	return fields
}

func parseDefault(flagType, value string) any {
	switch flagType {
	case "bool":
		parsed, _ := strconv.ParseBool(value)
		return parsed
	case "int", "int32", "int64":
		parsed, _ := strconv.Atoi(value)
		return parsed
	case "stringSlice":
		if value == "[]" || value == "" {
			return []string{}
		}
	}
	return value
}

func isFileField(name, description string) bool {
	return strings.Contains(name, "file") || strings.Contains(name, "csv") || strings.Contains(name, "mapping") ||
		strings.Contains(description, "csv file") || strings.Contains(description, "file path") || strings.Contains(description, "input file") ||
		strings.Contains(description, "output file") || strings.Contains(description, "template file")
}

func categoryFor(name string) string {
	for category, names := range categoryCommands {
		for _, candidate := range names {
			if candidate == name {
				return category
			}
		}
	}
	return "Advanced / Deprecated"
}

func title(value string) string {
	value = strings.ReplaceAll(value, "-", " ")
	runes := []rune(value)
	capitalize := true
	for index, r := range runes {
		if capitalize {
			runes[index] = unicode.ToUpper(r)
			capitalize = false
		}
		if unicode.IsSpace(r) {
			capitalize = true
		}
	}
	return string(runes)
}

func stringSet(values ...string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func SortCatalog(catalog []CommandDescriptor) {
	sort.SliceStable(catalog, func(i, j int) bool {
		if catalog[i].Category == catalog[j].Category {
			return catalog[i].Title < catalog[j].Title
		}
		return catalog[i].Category < catalog[j].Category
	})
}
