package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/razorfx9/IllumioOperationsConsole/utils"

	"github.com/razorfx9/IllumioOperationsConsole/cmd/adgroupexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/adgroupimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/appgroupflowsummary"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/autodenyrules"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/awslabel"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/azurelabel"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/azurenetwork"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/ccupdate"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/checkversion"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/cloudinventory"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/compatibility"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/containmentswitch"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/cspiplist"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/cwpexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/cwpimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/dagsync"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/deletehrefs"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/deleteunusedlabels"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/denyruleexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/denyruleimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/dupecheck"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/extract"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/findfqdn"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/flowimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/gcplabel"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/getpairingkey"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/hostparse"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/increasevenupdaterate"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/iplexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/iplimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/iplreplace"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/labeldimension"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/labelexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/labelgroupexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/labelgroupimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/labelimport"
	explorer "github.com/razorfx9/IllumioOperationsConsole/cmd/legacy-explorer"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/mislabel"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/nen"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/netscalersync"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/nicexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/nicmanage"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/pairingprofileexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/pcemgmt"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/permissionsexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/permissionsimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/portusage"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/processexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/ruleexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/ruleimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/rulesetexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/rulesetimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/secprincipalexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/secprincipalimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/servicefinder"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/subnet"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/svcexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/svcimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/templateimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/templatelist"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/traffic"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/umwlcleanup"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/unpair"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/unusedumwl"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/upgrade"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/venexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/venhealth"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/venimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/virtualserviceexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/vmsync"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/vnetpeeringreport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/wkldcleanup"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/wkldexport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/wkldimport"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/wkldiplmapping"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/wkldlabel"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/wkldreplicate"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// RootCmd calls the CLI
var RootCmd = &cobra.Command{
	Use: "workloader",
	Long: `
Workloader is a tool that helps manage resources in an Illumio PCE.`,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		viper.Set("debug", debug)
		viper.Set("update_pce", updatePCE)
		viper.Set("no_prompt", noPrompt)
		viper.Set("verbose", verbose)
		viper.Set("continue_on_error", continueOnError)
		viper.Set("log_file", logFile)
		// If the targetPCE is not set in the persistent flag, we clear it from the YAML
		if targetPCE == "" {
			viper.Set("target_pce", "")
		} else {
			viper.Set("target_pce", targetPCE)
		}

		// Set up Logging
		utils.SetUpLogging()

		//Output format
		outFormat = strings.ToLower(outFormat)
		if outFormat != "both" && outFormat != "stdout" && outFormat != "csv" {
			utils.LogError("Invalid out - must be csv, stdout, or both.")
		}
		viper.Set("output_format", outFormat)
		if err := viper.WriteConfig(); err != nil {
			utils.LogError(err.Error())
		}

		// Log the command
		if len(os.Args) > 1 {
			utils.LogStartCommand(strings.Join(os.Args, " "))
		}

	},
	PersistentPostRun: func(cmd *cobra.Command, args []string) {
		if len(os.Args) > 1 {
			utils.LogEndCommand(os.Args[1])
		}
	},
	Run: func(cmd *cobra.Command, args []string) {

		cmd.Help()
	},
}

var updatePCE, continueOnError, noPrompt, debug, verbose bool
var outFormat, targetPCE, configFile, logFile string

// All subcommand flags are taken care of in their package's init.
// Root init sets up everything else - all usage templates, Viper, etc.
func init() {

	// Disable sorting
	cobra.EnableCommandSorting = false

	// Login
	RootCmd.AddCommand(pcemgmt.AddPCECmd)
	RootCmd.AddCommand(pcemgmt.RemovePCECmd)
	RootCmd.AddCommand(pcemgmt.PCEListCmd)
	RootCmd.AddCommand(pcemgmt.AllPceCmd)
	RootCmd.AddCommand(pcemgmt.TargetPcesCmd)
	RootCmd.AddCommand(pcemgmt.SetProxyCmd)
	RootCmd.AddCommand(pcemgmt.ClearProxyCmd)
	RootCmd.AddCommand(SettingsCmd)

	// Import/Export
	RootCmd.AddCommand(wkldexport.WkldExportCmd)
	RootCmd.AddCommand(wkldimport.WkldImportCmd)
	RootCmd.AddCommand(venexport.VenExportCmd)
	RootCmd.AddCommand(venimport.VenImportCmd)
	RootCmd.AddCommand(iplexport.IplExportCmd)
	RootCmd.AddCommand(iplimport.IplImportCmd)
	RootCmd.AddCommand(iplreplace.IplReplaceCmd)
	RootCmd.AddCommand(labelexport.LabelExportCmd)
	RootCmd.AddCommand(labelimport.LabelImportCmd)
	RootCmd.AddCommand(labelgroupexport.LabelGroupExportCmd)
	RootCmd.AddCommand(labelgroupimport.LabelGroupImportCmd)
	RootCmd.AddCommand(labeldimension.LabelDimensionExportCmd)
	RootCmd.AddCommand(labeldimension.LabelDimensionImportCmd)
	RootCmd.AddCommand(svcimport.SvcImportCmd)
	RootCmd.AddCommand(svcexport.SvcExportCmd)
	RootCmd.AddCommand(rulesetexport.RuleSetExportCmd)
	RootCmd.AddCommand(rulesetimport.RuleSetImportCmd)
	RootCmd.AddCommand(ruleexport.RuleExportCmd)
	RootCmd.AddCommand(ruleimport.RuleImportCmd)
	RootCmd.AddCommand(denyruleexport.DenyRuleExportCmd)
	RootCmd.AddCommand(denyruleimport.DenyRuleImportCmd)
	RootCmd.AddCommand(cwpexport.ContainerProfileExportCmd)
	RootCmd.AddCommand(cwpimport.ContainerProfileImportCmd)
	RootCmd.AddCommand(adgroupexport.ADGroupExportCmd)
	RootCmd.AddCommand(adgroupimport.AdGroupImportCmd)
	RootCmd.AddCommand(permissionsexport.PermissionsExportCmd)
	RootCmd.AddCommand(permissionsimport.PermissionsImportCmd)
	RootCmd.AddCommand(secprincipalexport.SecPrincipalExportCmd)
	RootCmd.AddCommand(secprincipalimport.SecPrincipalImportCmd)
	RootCmd.AddCommand(pairingprofileexport.PairingProfileExportCmd)
	RootCmd.AddCommand(virtualserviceexport.VsExportCmd)
	RootCmd.AddCommand(flowimport.FlowImportCmd)
	RootCmd.AddCommand(templateimport.TemplateImportCmd)
	RootCmd.AddCommand(templatelist.TemplateListCmd)
	// RootCmd.AddCommand(templatecreate.TemplateCreateCmd)

	// Cloud commands
	RootCmd.AddCommand(pcemgmt.AddTenantCmd)
	RootCmd.AddCommand(cloudinventory.CloudInventoryCmd)
	RootCmd.AddCommand(vnetpeeringreport.VnetPeeringReportCmd)

	// Automation
	RootCmd.AddCommand(azurelabel.AzureLabelCmd)
	RootCmd.AddCommand(awslabel.AwsLabelCmd)
	RootCmd.AddCommand(gcplabel.GcpLabelCmd)
	RootCmd.AddCommand(azurenetwork.AzureNetworkCmd)
	RootCmd.AddCommand(subnet.SubnetCmd)
	RootCmd.AddCommand(hostparse.HostnameCmd)
	RootCmd.AddCommand(dagsync.DAGSyncCmd)
	RootCmd.AddCommand(vmsync.VCenterSyncCmd)
	RootCmd.AddCommand(nen.NENSWITCHCmd)
	RootCmd.AddCommand(nen.NENACLCmd)
	RootCmd.AddCommand(ccupdate.ContainerClusterUpdateCmd)
	RootCmd.AddCommand(cspiplist.CspIplistCmd)
	RootCmd.AddCommand(autodenyrules.AutoDenyRulesCmd)

	// Workload management
	RootCmd.AddCommand(wkldcleanup.WkldCleanUpCmd)
	RootCmd.AddCommand(compatibility.CompatibilityCmd)
	RootCmd.AddCommand(upgrade.UpgradeCmd)
	RootCmd.AddCommand(getpairingkey.GetPairingKey)
	RootCmd.AddCommand(unpair.UnpairCmd)
	RootCmd.AddCommand(deletehrefs.DeleteCmd)
	RootCmd.AddCommand(umwlcleanup.UMWLCleanUpCmd)
	RootCmd.AddCommand(nicmanage.NICManageCmd)
	RootCmd.AddCommand(containmentswitch.ContainmentSwitchCmd)
	RootCmd.AddCommand(increasevenupdaterate.IncreaseVENUpdateRateCmd)
	RootCmd.AddCommand(wkldreplicate.WkldReplicate)
	RootCmd.AddCommand(wkldlabel.WkldLabelCmd)

	// Label management
	RootCmd.AddCommand(deleteunusedlabels.LabelsDeleteUnusedCmd)

	// Reporting
	RootCmd.AddCommand(findfqdn.FindFQDNCmd)
	RootCmd.AddCommand(ruleexport.RuleUsageCmd)
	RootCmd.AddCommand(portusage.PortUsageCmd)
	RootCmd.AddCommand(mislabel.MisLabelCmd)
	RootCmd.AddCommand(dupecheck.DupeCheckCmd)
	RootCmd.AddCommand(appgroupflowsummary.AppGroupFlowSummaryCmd)
	RootCmd.AddCommand(traffic.TrafficCmd)
	RootCmd.AddCommand(explorer.ExplorerCmd)
	RootCmd.AddCommand(nicexport.NICExportCmd)
	RootCmd.AddCommand(servicefinder.ServiceFinderCmd)
	RootCmd.AddCommand(processexport.ProcessExportCmd)
	RootCmd.AddCommand(wkldiplmapping.WkldIPLMappingCmd)
	RootCmd.AddCommand(venhealth.VenHealthCmd)
	RootCmd.AddCommand(unusedumwl.UnusedUmwlCmd)

	// Version Commands
	RootCmd.AddCommand(versionCmd)
	RootCmd.AddCommand(checkversion.CheckVersionCmd)

	// NetScaler Sync
	RootCmd.AddCommand(netscalersync.NetScalerSyncCmd)

	// Undocumented
	RootCmd.AddCommand(extract.ExtractCmd)

	// Deprecated
	RootCmd.AddCommand(SetDefaultCmd)

	// Set the usage templates
	for _, c := range RootCmd.Commands() {
		c.SetUsageTemplate(utils.SubCmdTemplate())
	}
	RootCmd.SetUsageTemplate(utils.RootTemplate())

	// Persistent flags that will be passed into root command pre-run.
	RootCmd.PersistentFlags().StringVar(&configFile, "config-file", "", "path for workloader pce.yaml file.")
	RootCmd.PersistentFlags().StringVar(&logFile, "log-file", "workloader.log", "path for workloader log file.")
	RootCmd.PersistentFlags().BoolVar(&updatePCE, "update-pce", false, "Command will update the PCE after a single user prompt. Default will just log potentially changes to workloads.")
	RootCmd.PersistentFlags().BoolVar(&noPrompt, "no-prompt", false, "Remove the user prompt when used with update-pce.")
	RootCmd.PersistentFlags().BoolVar(&continueOnError, "continue-on-error", false, "Do not not exit on error. Use the workloader error-default command to set default behavior.")
	RootCmd.PersistentFlags().BoolVar(&debug, "debug", false, "Enable debug level logging for troubleshooting.")
	RootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "When debug is enabled, include the raw API responses. This makes workloader.log increase in size significantly.")
	RootCmd.PersistentFlags().StringVar(&outFormat, "out", "csv", "Output format. 3 options: csv, stdout, both")
	RootCmd.PersistentFlags().StringVar(&targetPCE, "pce", "", "PCE to use in command if not using default PCE.")

	RootCmd.Flags().SortFlags = false

	// Get Viper config location - need to do it here because this is running in init
	var configFileLocation string
	for i, arg := range os.Args {
		if arg == "--config-file" {
			configFileLocation = os.Args[i+1]
		}
	}

	// Setup Viper
	viper.SetConfigType("yaml")
	if configFileLocation != "" {
		viper.SetConfigFile(configFileLocation)
	} else if os.Getenv("ILLUMIO_CONFIG") != "" {
		viper.SetConfigFile(os.Getenv("ILLUMIO_CONFIG"))
	} else {
		viper.SetConfigFile("./pce.yaml")
	}
	viper.ReadInConfig()

}

// Execute is called by the CLI main function to initiate the Cobra application
func Execute() {
	if err := RootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// versionCmd returns the version of workloader
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print workloader version.",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("Version %s\r\n", utils.GetVersion())
		fmt.Printf("Previous commit: %s \r\n", utils.GetCommit())
	},
}

var continueOnErrorDefault, skipVersionCheck, defaultPCE, getAPIBehavior string

func init() {
	SettingsCmd.Flags().StringVar(&defaultPCE, "default-pce", "", "name of pce to be the deafult")
	SettingsCmd.Flags().StringVar(&continueOnErrorDefault, "continue-on-error-default", "", "continue or stop. continue is equivalent to always using the global continue-on-error flag")
	SettingsCmd.Flags().StringVar(&skipVersionCheck, "skip-version-check", "", "skip version check")
	SettingsCmd.Flags().StringVar(&getAPIBehavior, "api-behavior", "", "single or multi. single waits for each get api to the pce to complete before calling the next.")
}

var SettingsCmd = &cobra.Command{
	Use:   "settings",
	Short: "Use flags to change workloader settings for default pce, continuing on error default, and multi/single threaded get api call behavior. See flag options below.",
	Run: func(cmd *cobra.Command, args []string) {

		utils.LogStartCommand("settings")

		// Continue on error
		if continueOnErrorDefault != "" {
			if strings.ToLower(continueOnErrorDefault) != "continue" && strings.ToLower(continueOnErrorDefault) != "stop" {
				utils.LogError("continue-on-error-default must be stop or continue")
				os.Exit(1) // Force exit here regardless of what settings are
			}
			viper.Set("continue_on_error_default", strings.ToLower(continueOnErrorDefault))
			if err := viper.WriteConfig(); err != nil {
				utils.LogError(err.Error())
			}
			utils.LogInfo(fmt.Sprintf("continue_on_error_default set to %s", strings.ToLower(continueOnErrorDefault)), true)
		}

		// Skip version check
		if skipVersionCheck != "" {
			if strings.ToLower(skipVersionCheck) != "true" && strings.ToLower(skipVersionCheck) != "false" {
				utils.LogError("skip-version-check must be true or false")
				os.Exit(1) // Force exit here regardless of what settings are
			}
			skipVersionCheckBool, err := strconv.ParseBool(skipVersionCheck)
			if err != nil {
				utils.LogError("skip-version-check must be true or false")
			}
			viper.Set("skip_version_check", skipVersionCheckBool)
			if err := viper.WriteConfig(); err != nil {
				utils.LogError(err.Error())
			}
			utils.LogInfof(true, "skip_version_check set to %t", skipVersionCheckBool)
		}

		// Default PCE
		if defaultPCE != "" {
			if viper.Get(defaultPCE+".fqdn") == nil {
				utils.LogError(fmt.Sprintf("%s pce does not exist.", defaultPCE))
			}
			viper.Set("default_pce_name", defaultPCE)
			if err := viper.WriteConfig(); err != nil {
				utils.LogError(err.Error())
			}
			utils.LogInfo(fmt.Sprintf("%s is default pce", defaultPCE), true)
		}

		// Get API behavior
		if getAPIBehavior != "" {
			if strings.ToLower(getAPIBehavior) != "single" && strings.ToLower(getAPIBehavior) != "multi" {
				utils.LogError("api-behavior must be single or muti")
				os.Exit(1) // Force exit here regardless of what settings are
			}
			viper.Set("get_api_behavior", strings.ToLower(getAPIBehavior))
			if err := viper.WriteConfig(); err != nil {
				utils.LogError(err.Error())
			}
			utils.LogInfo(fmt.Sprintf("get_api_behavior set to %s", strings.ToLower(getAPIBehavior)), true)

		}

	},
}

var SetDefaultCmd = &cobra.Command{
	Use:   "set-default",
	Short: "Deprecated command. Use workloader settings --default-pce instead.",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Deprecated command. Use workloader settings --default-pce instead.")
	},
}
