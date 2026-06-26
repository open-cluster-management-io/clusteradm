// Copyright Contributors to the Open Cluster Management project
package hubaddon

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"helm.sh/helm/v3/pkg/release"
	"helm.sh/helm/v3/pkg/repo"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/klog/v2"

	"open-cluster-management.io/clusteradm/pkg/helpers"
	"open-cluster-management.io/clusteradm/pkg/helpers/parse"
	"open-cluster-management.io/clusteradm/pkg/version"
)

const (
	chartRepoURL  = "https://open-cluster-management.io/helm-charts"
	chartRepoName = "ocm"
)

func (o *Options) complete(_ *cobra.Command, _ []string) (err error) {
	klog.V(1).InfoS("addon options:", "dry-run", o.ClusteradmFlags.DryRun, "names", o.names, "output-file", o.outputFile)
	return nil
}

func (o *Options) validate() (err error) {
	err = o.ClusteradmFlags.ValidateHub()
	if err != nil {
		return err
	}

	addonNames := parse.UniqueNames(o.names)
	if len(addonNames) == 0 {
		return fmt.Errorf("names is missing")
	}

	for _, addonName := range addonNames {
		if addonName == DeprecatedArgocdAgent {
			// TODO: Remove following v1.5
			klog.Warningf("'argocd-agent' is now 'argocd-agent-addon'. References to 'argocd-agent' will be removed in a future release.")
		} else if _, ok := AddonCharts[addonName]; !ok {
			klog.Warningf("provided addon name is not recognized: %s", addonName)
		}
	}

	versionBundle, err := version.GetVersionBundle(o.bundleVersion, o.versionBundleFile)
	if err != nil {
		return err
	}

	o.versionBundle = versionBundle

	return nil
}

func (o *Options) run(ctx context.Context) error {
	var errs []error
	for _, addon := range parse.UniqueNames(o.names) {
		// TODO: Remove following v1.5
		if addon == DeprecatedArgocdAgent {
			addon = ArgocdAgentAddonName
		}
		fmt.Fprintf(o.Streams.Out, "Installing add-on %s on the hub cluster...\n", addon)
		if err := o.runWithHelmClient(ctx, addon); err != nil {
			fmt.Fprintf(o.Streams.ErrOut, "Error installing add-on %s on the hub cluster: %s\n", addon, err)
			errs = append(errs, err)
		}
	}

	return utilerrors.NewAggregate(errs)
}

func GetAddonCharts(addon string) []AddonChart {
	addonChartList, ok := AddonCharts[addon]
	if !ok {
		addonChartList = []AddonChart{{
			ChartName: addon,
			Namespace: "open-cluster-management",
		}}
	}

	return addonChartList
}

func (o *Options) runWithHelmClient(ctx context.Context, addon string) error {
	var errs []error

	for _, addonChart := range GetAddonCharts(addon) {
		fmt.Fprintf(o.Streams.Out, "Installing add-on chart %s in namespace %s...\n", addonChart.ChartName, addonChart.Namespace)
		o.Helm.WithNamespace(addonChart.Namespace)
		o.Helm.WithCreateNamespace(o.createNamespace)

		if err := o.Helm.PrepareChart(ctx, chartRepoName, chartRepoURL); err != nil {
			errs = append(errs, err)

			continue
		}

		if addonChart.CRDChartName != "" {
			if err := o.installCRDChart(ctx, addonChart); err != nil {
				return err
			}
		}

		if err := o.Helm.InstallChart(ctx, "hubaddon", addonChart.ChartName, chartRepoName); err != nil {
			errs = append(errs, err)
		}
	}

	return utilerrors.NewAggregate(errs)
}

func (o *Options) installCRDChart(ctx context.Context, addonChart AddonChart) error {
	// Install the CRDs from their own chart first. Helm does not reliably wait
	// for CRDs in a chart's crds/ folder before creating resources that use them.
	// Chart repos without the CRDs chart fall back to the addon chart's own crds/.
	// Uninstall keeps the CRDs release, so skip the install when it is already deployed.
	status, err := o.Helm.ReleaseStatus(addonChart.CRDChartName)
	if err != nil {
		return err
	}
	switch status {
	case "":
		err = o.Helm.InstallChart(ctx, "hubaddon", addonChart.CRDChartName, chartRepoName)
	case release.StatusDeployed:
		// Already installed, reuse it.
	default:
		// Helm refuses to install over any existing release history.
		return fmt.Errorf("release %s in namespace %s is %s, remove it with \"helm uninstall %[1]s -n %[2]s\" and retry",
			addonChart.CRDChartName, addonChart.Namespace, status)
	}
	switch {
	case errors.Is(err, repo.ErrNoChartName):
		klog.Warningf("chart %s not found in the %s repository, installing %s with its own CRDs",
			addonChart.CRDChartName, chartRepoName, addonChart.ChartName)
	case err != nil:
		return err
	case !o.ClusteradmFlags.DryRun && len(addonChart.CRDs) > 0:
		if err := o.waitForCRDs(ctx, addonChart.CRDs); err != nil {
			return err
		}
	}
	return nil
}

// waitForCRDs waits up to about a minute per CRD. Establishing the large Argo CD
// CRDs can take longer than WaitUntilCRDReady's ~6s budget on a busy API server.
func (o *Options) waitForCRDs(ctx context.Context, crds []string) error {
	_, apiExtensionsClient, _, err := helpers.GetClients(o.ClusteradmFlags.KubectlFactory)
	if err != nil {
		return err
	}
	fmt.Fprintf(o.Streams.Out, "Waiting for CRDs to be established: %s\n", strings.Join(crds, ", "))
	b := wait.Backoff{Duration: time.Second, Factor: 1.0, Steps: 60}
	for _, crd := range crds {
		if err := helpers.WaitCRDToBeReady(ctx, apiExtensionsClient, crd, b, false); err != nil {
			return err
		}
	}
	return nil
}
