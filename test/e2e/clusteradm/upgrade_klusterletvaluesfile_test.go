// Copyright Contributors to the Open Cluster Management project
package clusteradme2e

import (
	"fmt"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	operatorclient "open-cluster-management.io/api/client/operator/clientset/versioned"
	feature "open-cluster-management.io/api/feature"

	"open-cluster-management.io/clusteradm/test/e2e/util"
)

var _ = Describe("test clusteradm upgrade klusterlet with klusterlet values file", Ordered, Label("upgrade-klusterlet-klusterletvaluesfile"), func() {
	BeforeAll(func(ctx SpecContext) {
		By("reset e2e environment...")
		err := e2e.ClearEnv(ctx)
		Expect(err).NotTo(HaveOccurred())
	})

	var err error

	Context("upgrade klusterlet with klusterlet values file", func() {
		It("should upgrade klusterlet with configuration from file", func(ctx SpecContext) {
			By("init hub")
			clusterAdm := e2e.Clusteradm()
			err = clusterAdm.Init(
				"--context", e2e.Cluster().Hub().Context(),
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

			util.WaitClusterManagerApplied(ctx, operatorClient, e2e)

			By("managedcluster1 join hub with default configuration")
			err = e2e.Clusteradm().Join(
				"--context", e2e.Cluster().ManagedCluster1().Context(),
				"--hub-token", clusterAdm.Result().Token(),
				"--hub-apiserver", clusterAdm.Result().Host(),
				"--cluster-name", e2e.Cluster().ManagedCluster1().Name(),
				"--wait",
				"--force-internal-endpoint-lookup",
			)
			Expect(err).NotTo(HaveOccurred(), "managedcluster1 join error")

			By("hub accept managedcluster1")
			err = e2e.Clusteradm().Accept(
				"--clusters", e2e.Cluster().ManagedCluster1().Name(),
				"--wait",
				"--context", e2e.Cluster().Hub().Context(),
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm accept error")

			mcl1KubeClient, err := kubernetes.NewForConfig(e2e.Cluster().ManagedCluster1().KubeConfig())
			Expect(err).NotTo(HaveOccurred())

			By("Check the version of operator and agent")
			Eventually(func() error {
				err := util.CheckOperatorAndAgentVersion(ctx, mcl1KubeClient, bundleVersion, bundleVersion)
				if err != nil {
					logf.Log.Error(err, "failed to check operator and agent version")
				}
				return err
			}, 120*time.Second, 5*time.Second).Should(Succeed())

			By("upgrade klusterlet with advanced klusterlet file")

			klusterletValuesFile, err := filepath.Abs(filepath.Join("testdata", "klusterlet-values-upgrade.yaml"))
			Expect(err).NotTo(HaveOccurred(), "failed to get absolute path for klusterlet values file")

			err = e2e.Clusteradm().Upgrade(
				"klusterlet",
				"--bundle-version=latest",
				"--klusterlet-values-file", klusterletValuesFile,
				"--context", e2e.Cluster().ManagedCluster1().Context(),
			)
			Expect(err).NotTo(HaveOccurred(), "klusterlet upgrade with klusterlet values file error")

			By("verify klusterlet was upgraded with klusterlet values file")

			mc1OperatorClient, err := operatorclient.NewForConfig(e2e.Cluster().ManagedCluster1().KubeConfig())
			Expect(err).NotTo(HaveOccurred())

			Eventually(func() error {
				klusterlet, err := mc1OperatorClient.OperatorV1().Klusterlets().Get(ctx, "klusterlet", metav1.GetOptions{})
				if err != nil {
					return err
				}
				if klusterlet.Spec.NodePlacement.NodeSelector == nil {
					return fmt.Errorf("expected node selector to be set from file after upgrade")
				}
				if len(klusterlet.Spec.NodePlacement.Tolerations) == 0 {
					return fmt.Errorf("expected tolerations to be set from file after upgrade")
				}
				if klusterlet.Spec.WorkConfiguration == nil {
					return fmt.Errorf("expected work configuration to be set from file after upgrade")
				}
				foundFeatureGate := false
				for _, featureGate := range klusterlet.Spec.WorkConfiguration.FeatureGates {
					if featureGate.Feature == string(feature.RawFeedbackJsonString) {
						foundFeatureGate = true
					}
				}
				if !foundFeatureGate {
					return fmt.Errorf("expected feature gate %s to be set after upgrade", feature.RawFeedbackJsonString)
				}
				return nil
			}, 120*time.Second, 5*time.Second).Should(Succeed())
		})
	})
})
