// Copyright Contributors to the Open Cluster Management project
package hubaddon

import (
	"fmt"
	"strings"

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

	cmd.Flags().StringSliceVar(&o.names, "names", []string{}, "Comma-separated names of the add-ons to install from the "+ChartRepoURL+" repository. The built-in add-ons are: "+strings.Join(GetAddonNames(), ", "))
	cmd.Flags().StringVar(&o.values.Namespace, "namespace", "", "Namespace in which to install the add-ons. If not provided, the add-ons will be installed according to their chart.")
	cmd.Flags().BoolVar(&o.values.CreateNamespace, "create-namespace", false, "If true, automatically create the specified namespace.")
	cmd.Flags().StringVar(&o.chartVersion, "chart-version", "", "The chart version to use when deploying the hub add-on(s) (e.g. 0.6.0). Defaults to an empty string, which fetches the latest released version.")
	cmd.Flags().StringVar(&o.versionBundleFile, "bundle-version-overrides", "",
		"Path to a file containing version bundle overrides. Optional. If provided, overrides component versions within the selected version bundle.")

	return cmd
}
