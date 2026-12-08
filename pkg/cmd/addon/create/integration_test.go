// Copyright Contributors to the Open Cluster Management project

//go:build integration

package create

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/cli-runtime/pkg/genericiooptions"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	cmdutil "k8s.io/kubectl/pkg/cmd/util"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	addonapiv1alpha1 "open-cluster-management.io/api/addon/v1alpha1"
	addonv1alpha1client "open-cluster-management.io/api/client/addon/clientset/versioned"
	genericclioptionsclusteradm "open-cluster-management.io/clusteradm/pkg/genericclioptions"
)

var testEnv *envtest.Environment
var addonClient addonv1alpha1client.Interface
var testFlags *genericclioptionsclusteradm.ClusteradmFlags

var _ = ginkgo.BeforeSuite(func() {
	ginkgo.By("bootstrapping test environment")

	testEnv = &envtest.Environment{
		ErrorIfCRDPathMissing: true,
		CRDDirectoryPaths: []string{
			filepath.Join("..", "..", "..", "..", "vendor", "open-cluster-management.io", "api", "cluster", "v1"),
			filepath.Join("..", "..", "..", "..", "vendor", "open-cluster-management.io", "api", "addon", "v1alpha1"),
		},
	}

	cfg, err := testEnv.Start()
	gomega.Expect(err).ToNot(gomega.HaveOccurred())
	gomega.Expect(cfg).ToNot(gomega.BeNil())

	addonClient, err = addonv1alpha1client.NewForConfig(cfg)
	gomega.Expect(err).NotTo(gomega.HaveOccurred())

	f := cmdutil.NewFactory(integrationClientGetter{cfg: cfg})
	testFlags = genericclioptionsclusteradm.NewClusteradmFlags(f)
})

var _ = ginkgo.AfterSuite(func() {
	ginkgo.By("tearing down the test environment")

	err := testEnv.Stop()
	gomega.Expect(err).ToNot(gomega.HaveOccurred())
})

var _ = ginkgo.Describe("addon create integration", func() {
	var (
		suffix    string
		addonName string
	)

	streams := genericiooptions.IOStreams{In: os.Stdin, Out: os.Stdout, ErrOut: os.Stderr}

	ginkgo.BeforeEach(func() {
		suffix = rand.String(5)
	})

	ginkgo.AfterEach(func(ctx ginkgo.SpecContext) {
		if addonName == "" {
			return
		}

		err := addonClient.AddonV1alpha1().ClusterManagementAddOns().Delete(
			ctx, addonName, metav1.DeleteOptions{})
		if err != nil && !errors.IsNotFound(err) {
			gomega.Expect(err).ToNot(gomega.HaveOccurred())
		}

		templateName := fmt.Sprintf("%s-0.0.1", addonName)
		err = addonClient.AddonV1alpha1().AddOnTemplates().Delete(
			ctx, templateName, metav1.DeleteOptions{})
		if err != nil && !errors.IsNotFound(err) {
			gomega.Expect(err).ToNot(gomega.HaveOccurred())
		}
	})

	ginkgo.It("Should create ClusterManagementAddOn with placement reference", func(ctx ginkgo.SpecContext) {
		addonName = fmt.Sprintf("test-addon-%s", suffix)
		placementNamespace := fmt.Sprintf("placement-ns-%s", suffix)
		placementName := fmt.Sprintf("placement-%s", suffix)

		tmpFile, err := os.CreateTemp("", "manifest-*.yaml")
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		defer os.Remove(tmpFile.Name())

		manifestContent := `apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value`

		_, err = tmpFile.WriteString(manifestContent)
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		tmpFile.Close()

		o := &Options{
			ClusteradmFlags: testFlags,
			Name:            addonName,
			Version:         "0.0.1",
			PlacementRef:    fmt.Sprintf("%s/%s", placementNamespace, placementName),
			Labels:          []string{},
			FileNameFlags:   genericclioptions.FileNameFlags{Filenames: &[]string{tmpFile.Name()}, Recursive: new(true)},
			Streams:         streams,
		}

		err = o.Run(ctx)
		gomega.Expect(err).ToNot(gomega.HaveOccurred())

		cma, err := addonClient.AddonV1alpha1().ClusterManagementAddOns().Get(
			ctx, addonName, metav1.GetOptions{})
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		gomega.Expect(cma.Spec.InstallStrategy.Type).To(gomega.Equal(addonapiv1alpha1.AddonInstallStrategyPlacements))
		gomega.Expect(cma.Spec.InstallStrategy.Placements).To(gomega.HaveLen(1))
		gomega.Expect(cma.Spec.InstallStrategy.Placements[0].Namespace).To(gomega.Equal(placementNamespace))
		gomega.Expect(cma.Spec.InstallStrategy.Placements[0].Name).To(gomega.Equal(placementName))

		templateName := fmt.Sprintf("%s-0.0.1", addonName)
		template, err := addonClient.AddonV1alpha1().AddOnTemplates().Get(
			ctx, templateName, metav1.GetOptions{})
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		gomega.Expect(template.Spec.AddonName).To(gomega.Equal(addonName))
	})

	ginkgo.It("Should create ClusterManagementAddOn without placement reference", func(ctx ginkgo.SpecContext) {
		addonName = fmt.Sprintf("test-addon-no-placement-%s", suffix)

		tmpFile, err := os.CreateTemp("", "manifest-*.yaml")
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		defer os.Remove(tmpFile.Name())

		manifestContent := `apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value`

		_, err = tmpFile.WriteString(manifestContent)
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		tmpFile.Close()

		o := &Options{
			ClusteradmFlags: testFlags,
			Name:            addonName,
			Version:         "0.0.1",
			PlacementRef:    "",
			Labels:          []string{},
			FileNameFlags:   genericclioptions.FileNameFlags{Filenames: &[]string{tmpFile.Name()}, Recursive: new(true)},
			Streams:         streams,
		}

		err = o.Run(ctx)
		gomega.Expect(err).ToNot(gomega.HaveOccurred())

		cma, err := addonClient.AddonV1alpha1().ClusterManagementAddOns().Get(
			ctx, addonName, metav1.GetOptions{})
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		gomega.Expect(cma.Spec.InstallStrategy.Type).To(gomega.Equal(addonapiv1alpha1.AddonInstallStrategyManual))
		gomega.Expect(cma.Spec.InstallStrategy.Placements).To(gomega.BeNil())
	})
})

type integrationClientGetter struct {
	cfg *rest.Config
}

func (t integrationClientGetter) ToRESTConfig() (*rest.Config, error) {
	return t.cfg, nil
}

func (t integrationClientGetter) ToDiscoveryClient() (discovery.CachedDiscoveryInterface, error) {
	discoveryClient, _ := discovery.NewDiscoveryClientForConfig(t.cfg)
	return memory.NewMemCacheClient(discoveryClient), nil
}

func (t integrationClientGetter) ToRESTMapper() (meta.RESTMapper, error) {
	client, _ := t.ToDiscoveryClient()
	return restmapper.NewDeferredDiscoveryRESTMapper(client), nil
}

func (t integrationClientGetter) ToRawKubeConfigLoader() clientcmd.ClientConfig {
	return clientcmd.NewDefaultClientConfig(clientcmdapi.Config{}, nil)
}
