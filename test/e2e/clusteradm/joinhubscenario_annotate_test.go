// Copyright Contributors to the Open Cluster Management project
package clusteradme2e

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	operatorv1 "open-cluster-management.io/api/operator/v1"

	"open-cluster-management.io/clusteradm/test/e2e/util"
)

var _ = Describe("test clusteradm join with annotations", Label("join-hub-annotate"), func() {
	BeforeEach(func(ctx SpecContext) {
		By("clear e2e environment...")
		err := e2e.ClearEnv(ctx)
		Expect(err).NotTo(HaveOccurred())
	})

	Context("join hub scenario with annotations", func() {
		var err error

		It("should managedclusters join with annotations and be accepted successfully", func(ctx SpecContext) {
			By("init hub")
			clusterAdm := e2e.Clusteradm()
			err = clusterAdm.Init(
				"--context", e2e.Cluster().Hub().Context(),
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

			util.WaitClusterManagerApplied(ctx, operatorClient, e2e)

			By("managedcluster1 join hub with annotations")
			err = e2e.Clusteradm().Join(
				"--context", e2e.Cluster().ManagedCluster1().Context(),
				"--hub-token", clusterAdm.Result().Token(), "--hub-apiserver", clusterAdm.Result().Host(),
				"--cluster-name", e2e.Cluster().ManagedCluster1().Name(),
				"--wait",
				"--force-internal-endpoint-lookup",
				"--klusterlet-annotation", "foo=bar",
				"--klusterlet-annotation", "test=value",
			)
			Expect(err).NotTo(HaveOccurred(), "managedcluster1 join error")
			Eventually(func() error {
				return util.ValidateImagePullSecret(ctx, managedClusterKubeClient,
					"e30=", "open-cluster-management")
			}, time.Second*120, time.Second*2).ShouldNot(HaveOccurred())

			By("hub accept managedcluster1")
			err = e2e.Clusteradm().Accept(
				"--clusters", e2e.Cluster().ManagedCluster1().Name(),
				"--wait",
				"--context", e2e.Cluster().Hub().Context(),
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm accept error")

			By("verify managedcluster1 has correct annotations")
			managedCluster, err := clusterClient.ClusterV1().ManagedClusters().Get(
				ctx, e2e.Cluster().ManagedCluster1().Name(), metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			annotations := managedCluster.GetAnnotations()
			Expect(annotations).NotTo(BeNil())
			Expect(annotations[operatorv1.ClusterAnnotationsKeyPrefix+"/foo"]).To(Equal("bar"))
			Expect(annotations[operatorv1.ClusterAnnotationsKeyPrefix+"/test"]).To(Equal("value"))
		})
	})
})
