// Copyright Contributors to the Open Cluster Management project
package clusteradme2e

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/client-go/kubernetes"
	"open-cluster-management.io/clusteradm/pkg/version"
	"open-cluster-management.io/clusteradm/test/e2e/util"
)

var _ = Describe("test clusteradm upgrade clustermanager and klusterlets", Ordered, Label("upgrade"), func() {

	BeforeAll(func(ctx SpecContext) {
		By("reset e2e environment...")
		err := e2e.ClearEnv(ctx)
		Expect(err).NotTo(HaveOccurred())
	})

	var err error

	It("run cluster manager and klusterlet upgrade version latest ", func(ctx SpecContext) {
		By("init hub with service account")
		clusteradmDefault := e2e.Clusteradm().WithVersion("default")
		err = clusteradmDefault.Init(
			"--context", e2e.Cluster().Hub().Context(),
		)
		Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

		By("Check the version of operator and controller")
		Eventually(func() error {
			return util.CheckOperatorAndManagerVersion(ctx, kubeClient, version.GetDefaultBundleVersion(), version.GetDefaultBundleVersion())
		}, 120*time.Second, 5*time.Second).Should(Succeed())

		By("managedcluster1 join hub")
		err = clusteradmDefault.Join(
			"--context", e2e.Cluster().ManagedCluster1().Context(),
			"--hub-token", clusteradmDefault.Result().Token(), "--hub-apiserver", clusteradmDefault.Result().Host(),
			"--cluster-name", e2e.Cluster().ManagedCluster1().Name(),
			"--wait",
			"--force-internal-endpoint-lookup",
		)
		Expect(err).NotTo(HaveOccurred(), "managedcluster1 join error")

		By("hub accept managedcluster1")
		err = clusteradmDefault.Accept(
			"--clusters", e2e.Cluster().ManagedCluster1().Name(),
			"--wait",
			"--context", e2e.Cluster().Hub().Context(),
		)
		Expect(err).NotTo(HaveOccurred(), "clusteradm accept error")

		mcl1KubeClient, err := kubernetes.NewForConfig(e2e.Cluster().ManagedCluster1().KubeConfig())
		Expect(err).NotTo(HaveOccurred())

		By("Check the version of operator and agent")
		Eventually(func() error {
			return util.CheckOperatorAndAgentVersion(ctx, mcl1KubeClient, bundleVersion, version.GetDefaultBundleVersion())
		}, 120*time.Second, 5*time.Second).Should(Succeed())

		err = e2e.Clusteradm().Upgrade(
			"clustermanager",
			"--context", e2e.Cluster().Hub().Context(),
			"--wait",
		)

		Expect(err).NotTo(HaveOccurred(), "clusteradm upgrade error")

		By("Upgrade to the latest version")
		Eventually(func() error {
			return util.CheckOperatorAndManagerVersion(ctx, kubeClient, bundleVersion, bundleVersion)
		}, 120*time.Second, 5*time.Second).Should(Succeed())

		err = e2e.Clusteradm().Upgrade(
			"klusterlet",
			"--context", e2e.Cluster().ManagedCluster1().Context(),
			"--wait",
		)
		Expect(err).NotTo(HaveOccurred(), "klusterlet upgrade error")

		Eventually(func() error {
			return util.CheckOperatorAndAgentVersion(ctx, mcl1KubeClient, bundleVersion, bundleVersion)
		}, 120*time.Second, 5*time.Second).Should(Succeed())
	})
})
