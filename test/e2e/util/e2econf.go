// Copyright Contributors to the Open Cluster Management project
package util

import (
	"context"

	"k8s.io/client-go/rest"
)

type TestE2eConfig struct {
	values  *values
	version string

	KubeConfigPath string

	ClearEnv func(ctx context.Context) error
}

//nolint:revive
func (tec *TestE2eConfig) Cluster() *clusterValues {
	return tec.values.cv
}

//nolint:revive
func (tec *TestE2eConfig) Clusteradm() clusteradmInterface {
	return &clusteradm{version: tec.version}
}

func (tec *TestE2eConfig) HubKubeConfig() *rest.Config { return tec.values.cv.Hub().kubeConfig }

func (tec *TestE2eConfig) ManagedClusterKubeConfig() *rest.Config {
	return tec.values.cv.ManagedCluster1().kubeConfig
}
