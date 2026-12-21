// Copyright Contributors to the Open Cluster Management project

//go:build integration

package enable

import (
	"fmt"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	addonv1beta1 "open-cluster-management.io/api/addon/v1beta1"
	clusterapiv1 "open-cluster-management.io/api/cluster/v1"
)

var _ = Describe("addon enable", func() {
	// Array of addons to check
	addons := []string{
		"argocd",
		"governance-policy-framework",
		"config-policy-controller",
	}

	var (
		cluster1Name string
		cluster2Name string
		suffix       string
		err          error
	)

	BeforeEach(func() {
		suffix = rand.String(5)
		cluster1Name = fmt.Sprintf("cluster-%s", suffix)
		cluster2Name = fmt.Sprintf("cluster-%s", rand.String(5))
	})

	AfterEach(func(ctx SpecContext) {
		By("Delete cluster management add-on")
		for _, addon := range addons {
			err = addonClient.AddonV1beta1().ClusterManagementAddOns().Delete(
				ctx, addon, metav1.DeleteOptions{})
			if err != nil && !errors.IsNotFound(err) {
				Expect(err).ToNot(HaveOccurred())
			}
		}
	})

	assertCreatingClusters := func(ctx SpecContext, clusterName string) {
		By(fmt.Sprintf("Create %s cluster", clusterName))

		cluster := &clusterapiv1.ManagedCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name: clusterName,
			},
		}

		_, err = clusterClient.ClusterV1().ManagedClusters().Create(ctx, cluster, metav1.CreateOptions{})
		Expect(err).ToNot(HaveOccurred())

		ns := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: clusterName,
			},
		}
		_, err := kubeClient.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
		Expect(err).ToNot(HaveOccurred())
	}

	assertCreatingClusterManagementAddOn := func(ctx SpecContext, cmaName string) {
		By(fmt.Sprintf("Create %s ClusterManagementAddOn", cmaName))

		cma := &addonv1beta1.ClusterManagementAddOn{
			ObjectMeta: metav1.ObjectMeta{
				Name: cmaName,
			},
			Spec: addonv1beta1.ClusterManagementAddOnSpec{
				InstallStrategy: addonv1beta1.InstallStrategy{
					Type: addonv1beta1.AddonInstallStrategyManual,
				},
			},
		}

		_, err = addonClient.AddonV1beta1().ClusterManagementAddOns().Create(
			ctx, cma, metav1.CreateOptions{})
		Expect(err).ToNot(HaveOccurred())
	}

	streams := genericiooptions.IOStreams{In: os.Stdin, Out: os.Stdout, ErrOut: os.Stderr}

	// Generate entries for the `runWithClient` test table
	addonTests := []TableEntry{}
	for _, addon := range addons {
		addonTests = append(addonTests, Entry(addon, addon))
	}

	DescribeTableSubtree("runWithClient",
		func(addon string) {
			It("Should create ManagedClusterAddOn "+addon+" in each ManagedCluster namespace successfully", func(ctx SpecContext) {
				assertCreatingClusters(ctx, cluster1Name)
				assertCreatingClusters(ctx, cluster2Name)
				assertCreatingClusterManagementAddOn(ctx, addon)

				o := Options{
					Namespace: "open-cluster-management-agent-addon",
					Streams:   streams,
				}

				clusters := []string{cluster1Name, cluster2Name}

				err := o.runWithClient(ctx, clusterClient, addonClient, []string{addon}, clusters)
				Expect(err).ToNot(HaveOccurred())

				for _, cluster := range clusters {
					Eventually(
						addonClient.AddonV1beta1().ManagedClusterAddOns(cluster).Get,
						eventuallyTimeout, eventuallyInterval,
					).WithArguments(
						ctx, addon, metav1.GetOptions{},
					).ShouldNot(BeNil())
				}
			})
		},
		addonTests,
	)

	Context("runWithClient - invalid configurations", func() {
		It("Should not create a ManagedClusterAddOn because ManagedCluster doesn't exist", func(ctx SpecContext) {
			for _, addon := range addons {
				assertCreatingClusterManagementAddOn(ctx, addon)
			}

			clusterName := "no-such-cluster"
			o := Options{
				Streams: streams,
			}

			clusters := []string{clusterName}

			err := o.runWithClient(ctx, clusterClient, addonClient, addons, clusters)
			Expect(err).To(HaveOccurred())
		})

		It("Should not create a ManagedClusterAddOn because ClusterManagementAddOn doesn't exist", func(ctx SpecContext) {
			assertCreatingClusters(ctx, cluster1Name)

			o := Options{
				Namespace: "open-cluster-management-agent-addon",
				Streams:   streams,
			}

			clusters := []string{cluster1Name, cluster1Name, cluster1Name}

			err := o.runWithClient(ctx, clusterClient, addonClient, addons, clusters)
			Expect(err).To(HaveOccurred())
		})
	})

	Context("addon enable with config file", func() {
		var (
			configNamespace string
			configName      string
		)

		BeforeEach(func(ctx SpecContext) {
			configNamespace = fmt.Sprintf("config-ns-%s", rand.String(5))
			configName = fmt.Sprintf("config-%s", rand.String(5))

			// Create namespace for config
			ns := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: configNamespace,
				},
			}
			_, err := kubeClient.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
			Expect(err).ToNot(HaveOccurred())
		})

		AfterEach(func(ctx SpecContext) {
			// Clean up AddOnDeploymentConfig
			err := addonClient.AddonV1beta1().AddOnDeploymentConfigs(configNamespace).Delete(
				ctx, configName, metav1.DeleteOptions{})
			if err != nil && !errors.IsNotFound(err) {
				Expect(err).ToNot(HaveOccurred())
			}

			// Clean up namespace
			err = kubeClient.CoreV1().Namespaces().Delete(
				ctx, configNamespace, metav1.DeleteOptions{})
			if err != nil && !errors.IsNotFound(err) {
				Expect(err).ToNot(HaveOccurred())
			}
		})

		It("Should create ManagedClusterAddOn with configs from file", func(ctx SpecContext) {
			assertCreatingClusters(ctx, cluster1Name)
			assertCreatingClusterManagementAddOn(ctx, "argocd")

			// Create a config file
			configContent := fmt.Sprintf(`apiVersion: addon.open-cluster-management.io/v1alpha1
kind: AddOnDeploymentConfig
metadata:
  name: %s
  namespace: %s
spec:
  customizedVariables:
  - name: LOG_LEVEL
    value: "debug"
`, configName, configNamespace)

			tmpFile, err := os.CreateTemp("", "addon-config-*.yaml")
			Expect(err).ToNot(HaveOccurred())
			defer os.Remove(tmpFile.Name())

			_, err = tmpFile.WriteString(configContent)
			Expect(err).ToNot(HaveOccurred())
			tmpFile.Close()

			o := Options{
				Namespace:  "open-cluster-management-agent-addon",
				ConfigFile: tmpFile.Name(),
				Streams:    streams,
			}

			// Set up factory for the options
			o.ClusteradmFlags = testFlags

			clusters := []string{cluster1Name}

			err = o.runWithClient(ctx, clusterClient, addonClient, []string{"argocd"}, clusters)
			Expect(err).ToNot(HaveOccurred())

			// Verify ManagedClusterAddOn was created with configs
			mca, err := addonClient.AddonV1beta1().ManagedClusterAddOns(cluster1Name).Get(
				ctx, "argocd", metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())
			Expect(mca.Spec.Configs).To(HaveLen(1))
			Expect(mca.Spec.Configs[0].Group).To(Equal("addon.open-cluster-management.io"))
			Expect(mca.Spec.Configs[0].Resource).To(Equal("addondeploymentconfigs"))
			Expect(mca.Spec.Configs[0].Namespace).To(Equal(configNamespace))
			Expect(mca.Spec.Configs[0].Name).To(Equal(configName))

			// Verify AddOnDeploymentConfig was created
			adc, err := addonClient.AddonV1beta1().AddOnDeploymentConfigs(configNamespace).Get(
				ctx, configName, metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())
			Expect(adc.Name).To(Equal(configName))
		})

		It("Should create ManagedClusterAddOn with multiple configs from file", func(ctx SpecContext) {
			assertCreatingClusters(ctx, cluster1Name)
			assertCreatingClusterManagementAddOn(ctx, "governance-policy-framework")

			config1Name := fmt.Sprintf("config1-%s", rand.String(5))
			config2Name := fmt.Sprintf("config2-%s", rand.String(5))

			// Create a config file with multiple configs
			configContent := fmt.Sprintf(`apiVersion: addon.open-cluster-management.io/v1alpha1
kind: AddOnDeploymentConfig
metadata:
  name: %s
  namespace: %s
spec:
  customizedVariables:
  - name: LOG_LEVEL
    value: "debug"
---
apiVersion: addon.open-cluster-management.io/v1alpha1
kind: AddOnDeploymentConfig
metadata:
  name: %s
  namespace: %s
spec:
  customizedVariables:
  - name: REPLICAS
    value: "3"
`, config1Name, configNamespace, config2Name, configNamespace)

			tmpFile, err := os.CreateTemp("", "addon-config-*.yaml")
			Expect(err).ToNot(HaveOccurred())
			defer os.Remove(tmpFile.Name())

			_, err = tmpFile.WriteString(configContent)
			Expect(err).ToNot(HaveOccurred())
			tmpFile.Close()

			o := Options{
				Namespace:  "open-cluster-management-agent-addon",
				ConfigFile: tmpFile.Name(),
				Streams:    streams,
			}

			// Set up factory for the options
			o.ClusteradmFlags = testFlags

			clusters := []string{cluster1Name}

			err = o.runWithClient(ctx, clusterClient, addonClient, []string{"governance-policy-framework"}, clusters)
			Expect(err).ToNot(HaveOccurred())

			// Verify ManagedClusterAddOn was created with multiple configs
			mca, err := addonClient.AddonV1beta1().ManagedClusterAddOns(cluster1Name).Get(
				ctx, "governance-policy-framework", metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())
			Expect(mca.Spec.Configs).To(HaveLen(2))

			// Check first config
			Expect(mca.Spec.Configs[0].Group).To(Equal("addon.open-cluster-management.io"))
			Expect(mca.Spec.Configs[0].Resource).To(Equal("addondeploymentconfigs"))
			Expect(mca.Spec.Configs[0].Namespace).To(Equal(configNamespace))
			Expect(mca.Spec.Configs[0].Name).To(Equal(config1Name))

			// Check second config
			Expect(mca.Spec.Configs[1].Group).To(Equal("addon.open-cluster-management.io"))
			Expect(mca.Spec.Configs[1].Resource).To(Equal("addondeploymentconfigs"))
			Expect(mca.Spec.Configs[1].Namespace).To(Equal(configNamespace))
			Expect(mca.Spec.Configs[1].Name).To(Equal(config2Name))

			// Verify both AddOnDeploymentConfigs were created
			_, err = addonClient.AddonV1beta1().AddOnDeploymentConfigs(configNamespace).Get(
				ctx, config1Name, metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())

			_, err = addonClient.AddonV1beta1().AddOnDeploymentConfigs(configNamespace).Get(
				ctx, config2Name, metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())

			// Clean up additional configs
			err = addonClient.AddonV1beta1().AddOnDeploymentConfigs(configNamespace).Delete(
				ctx, config1Name, metav1.DeleteOptions{})
			Expect(err).ToNot(HaveOccurred())

			err = addonClient.AddonV1beta1().AddOnDeploymentConfigs(configNamespace).Delete(
				ctx, config2Name, metav1.DeleteOptions{})
			Expect(err).ToNot(HaveOccurred())
		})

		It("Should work without config file when not provided", func(ctx SpecContext) {
			assertCreatingClusters(ctx, cluster1Name)
			assertCreatingClusterManagementAddOn(ctx, "config-policy-controller")

			o := Options{
				Namespace:  "open-cluster-management-agent-addon",
				ConfigFile: "", // No config file
				Streams:    streams,
			}

			// Set up factory for the options
			o.ClusteradmFlags = testFlags

			clusters := []string{cluster1Name}

			err := o.runWithClient(ctx, clusterClient, addonClient, []string{"config-policy-controller"}, clusters)
			Expect(err).ToNot(HaveOccurred())

			// Verify ManagedClusterAddOn was created without configs.
			// The default install namespace is left to the addon manager.
			mca, err := addonClient.AddonV1beta1().ManagedClusterAddOns(cluster1Name).Get(
				ctx, "config-policy-controller", metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())
			Expect(mca.Spec.Configs).To(BeNil())
		})

		It("Should return error when config file does not exist", func(ctx SpecContext) {
			assertCreatingClusters(ctx, cluster1Name)
			assertCreatingClusterManagementAddOn(ctx, "argocd")

			o := Options{
				Namespace:  "open-cluster-management-agent-addon",
				ConfigFile: "/nonexistent/path/to/config.yaml",
				Streams:    streams,
			}

			// Set up factory for the options
			o.ClusteradmFlags = testFlags

			clusters := []string{cluster1Name}

			err := o.runWithClient(ctx, clusterClient, addonClient, []string{"argocd"}, clusters)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("failed to read config file"))
		})
	})
})
