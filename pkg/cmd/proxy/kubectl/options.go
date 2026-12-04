// Copyright Contributors to the Open Cluster Management project
package kubectl

import (
	"sigs.k8s.io/kustomize/kyaml/errors"

	genericclioptionsclusteradm "open-cluster-management.io/clusteradm/pkg/genericclioptions"
)

// Options: only support use in-cluster certificates
type Options struct {
	// ClusteradmFlags: The generic options from the clusteradm cli-runtime.
	ClusteradmFlags *genericclioptionsclusteradm.ClusteradmFlags

	ClusterOption         *genericclioptionsclusteradm.ClusterOption
	managedServiceAccount string
	kubectlArgs           string
	interactiveMode       bool
}

func newOptions(clusteradmFlags *genericclioptionsclusteradm.ClusteradmFlags) *Options {
	return &Options{
		ClusteradmFlags: clusteradmFlags,
		ClusterOption:   genericclioptionsclusteradm.NewClusterOption(),
	}
}

func (o *Options) validate() error {
	if len(o.ClusterOption.Clusters) > 0 {
		return errors.Errorf("proxy kubectl only supports a single cluster, use --cluster instead of --clusters")
	}
	if o.ClusterOption.Cluster == "" {
		return errors.Errorf("--cluster is required")
	}
	if err := o.ClusterOption.Validate(); err != nil {
		return err
	}
	if o.managedServiceAccount == "" {
		return errors.Errorf("managedServiceAccount is required")
	}
	return nil
}
