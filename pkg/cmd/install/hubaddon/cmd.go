// Copyright Contributors to the Open Cluster Management project
package hubaddon

import (
	"fmt"

	genericclioptionsclusteradm "open-cluster-management.io/clusteradm/pkg/genericclioptions"
	clusteradmhelpers "open-cluster-management.io/clusteradm/pkg/helpers"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"
)

var example = `
# Install built-in add-ons to the hub cluster
%[1]s install hub-addon --names argocd
%[1]s install hub-addon --names argocd-agent-addon
%[1]s install hub-addon --names governance-policy-framework
`

// NewCmd...
func NewCmd(clusteradmFlags *genericclioptionsclusteradm.ClusteradmFlags, streams genericiooptions.IOStreams) *cobra.Command {
	o := newOptions(clusteradmFlags, streams)

	cmd := &cobra.Command{
		Use:          "hub-addon",
		Short:        "install hub-addon",
		Long:         "Install specific built-in add-on(s) to the hub cluster",
		Example:      fmt.Sprintf(example, clusteradmhelpers.GetExampleHeader()),
		SilenceUsage: true,
		PreRunE: func(c *cobra.Command, args []string) error {
			clusteradmhelpers.DryRunMessage(clusteradmFlags.DryRun)

			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := o.complete(c, args); err != nil {
				return err
			}
			if err := o.validate(); err != nil {
				return err
			}
			if err := o.run(c.Context()); err != nil {
				return err
			}

			return nil
		},
	}

	cmd.Flags().StringSliceVar(&o.names, "names", []string{}, "Comma-separated names of the add-ons to install. The built-in add-ons are: argocd, argocd-agent-addon, governance-policy-framework")
	cmd.Flags().StringVar(&o.values.Namespace, "namespace", "open-cluster-management", "Namespace of the built-in add-on to install. Defaults to open-cluster-management")
	cmd.Flags().BoolVar(&o.values.CreateNamespace, "create-namespace", false, "If true, automatically create the specified namespace")
	cmd.Flags().StringVar(&o.outputFile, "output-file", "", "Copy the generated resources into the specified file")
	cmd.Flags().StringVar(&o.bundleVersion, "bundle-version", "default",
		"The image version tag to use when deploying the hub add-on(s) (e.g. v0.6.0). Defaults to the latest released version. You can also set \"latest\" to install the latest development version.")
	cmd.Flags().StringVar(&o.versionBundleFile, "bundle-version-overrides", "",
		"Path to a file containing version bundle overrides. Optional. If provided, overrides component versions within the selected version bundle.")
	cmd.Flags().StringVar(&o.chartVersion, "chart-version", "", "The chart version to use when deploying the hub add-on(s) (e.g. 0.6.0). Defaults to an empty string, which fetches the latest released version.")

	return cmd
}
