// Copyright Contributors to the Open Cluster Management project
package clusteradme2e

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"open-cluster-management.io/clusteradm/test/e2e/util"
)

var _ = Describe("test clusteradm with timeout", Label("join-hub-timeout"), func() {
	BeforeEach(func(ctx SpecContext) {
		By("clear e2e environment...")
		err := e2e.ClearEnv(ctx)
		Expect(err).NotTo(HaveOccurred())
	})

	Context("join hub scenario with timeout", func() {
		var err error

		It("should managedcluster join and accepted successfully", func(ctx SpecContext) {
			By("init hub with timeout")
			clusterAdm := e2e.Clusteradm()
			err = clusterAdm.Init(
				"--timeout", "400",
				"--context", e2e.Cluster().Hub().Context(),
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

			util.WaitClusterManagerApplied(ctx, operatorClient, e2e)

			By("managedcluster1 join hub")
			err = e2e.Clusteradm().Join(
				"--context", e2e.Cluster().ManagedCluster1().Context(),
				"--hub-token", clusterAdm.Result().Token(), "--hub-apiserver", clusterAdm.Result().Host(),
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
		})
	})
})
