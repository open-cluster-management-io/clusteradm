// Copyright Contributors to the Open Cluster Management project
package hubaddon

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"
	"k8s.io/klog/v2"

	addonclientset "open-cluster-management.io/api/client/addon/clientset/versioned"

	hubaddoninstall "open-cluster-management.io/clusteradm/pkg/cmd/install/hubaddon"
	"open-cluster-management.io/clusteradm/pkg/helpers/parse"
)

func (o *Options) complete(_ *cobra.Command, _ []string) (err error) {
	klog.V(1).InfoS("addon options:", "dry-run", o.ClusteradmFlags.DryRun, "names", o.names)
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
		if addonName == hubaddoninstall.DeprecatedArgocdAgent {
			// TODO: Remove following v1.5
			klog.Warningf("'argocd-agent' is renamed to 'argocd-agent-addon'. References to 'argocd-agent' will be removed in a future release.")
		} else if _, ok := hubaddoninstall.AddonCharts[addonName]; !ok {
			klog.Warningf("provided addon name is not recognized: %s", addonName)
		}
	}

	return nil
}

func (o *Options) run(ctx context.Context) error {
	var errs []error
	for _, a := range parse.UniqueNames(o.names) {
		// TODO: Remove following v1.5
		if a == hubaddoninstall.DeprecatedArgocdAgent {
			a = hubaddoninstall.ArgocdAgentAddonName
		}
		if _, ok := hubaddoninstall.AddonCharts[a]; ok {
			if err := o.checkExistingAddon(ctx, a); err != nil {
				errs = append(errs, err)
				continue
			}
		} else {
			klog.Warningf("skipping add-on check--provided addon name is not recognized: %s", a)
		}
		err := o.runWithHelmClient(a)
		if err != nil {
			errs = append(errs, err)
		}
	}

	return utilerrors.NewAggregate(errs)
}

func (o *Options) runWithHelmClient(addon string) error {
	var errs []error

	for _, addonChart := range hubaddoninstall.GetAddonCharts(addon) {
		o.Helm.WithNamespace(addonChart.Namespace)
		o.Helm.WithReleaseCmdLabel("hubaddon")

		if err := o.Helm.UninstallRelease(addonChart.ChartName); err != nil {
			errs = append(errs, err)
		}
	}

	return utilerrors.NewAggregate(errs)
}

func (o *Options) checkExistingAddon(ctx context.Context, name string) error {
	restConfig, err := o.ClusteradmFlags.KubectlFactory.ToRESTConfig()
	if err != nil {
		return err
	}

	addonClient, err := addonclientset.NewForConfig(restConfig)
	if err != nil {
		return err
	}

	addons, err := addonClient.AddonV1alpha1().ManagedClusterAddOns(metav1.NamespaceAll).List(ctx, metav1.ListOptions{
		FieldSelector: fmt.Sprintf("metadata.name=%s", name),
	})
	if err != nil {
		return err
	}

	if len(addons.Items) > 0 {
		var enabledClusters []string
		for _, addon := range addons.Items {
			enabledClusters = append(enabledClusters, addon.Namespace)
		}
		return fmt.Errorf("there are still addons for %s enabled on some clusters. "+
			"Run `clusteradm addon disable --names %s --clusters %s` to disable addons",
			name, name, strings.Join(enabledClusters, ","))
	}
	return nil
}
