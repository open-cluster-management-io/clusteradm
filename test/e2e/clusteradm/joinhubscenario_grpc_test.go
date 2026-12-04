// Copyright Contributors to the Open Cluster Management project
package clusteradme2e

import (
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterapiv1 "open-cluster-management.io/api/cluster/v1"
	operatorv1 "open-cluster-management.io/api/operator/v1"

	"open-cluster-management.io/clusteradm/test/e2e/util"
)

var _ = Describe("test clusteradm join with grpc", Label("join-hub-grpc"), func() {
	BeforeEach(func(ctx SpecContext) {
		By("clear e2e environment...")
		err := e2e.ClearEnv(ctx)
		Expect(err).NotTo(HaveOccurred())
	})
	AfterEach(func(ctx SpecContext) {
		err := util.WaitClustersDeleted(ctx, e2e.Cluster().Hub().KubeConfig())
		Expect(err).NotTo(HaveOccurred())

		err = e2e.Clusteradm().Unjoin(
			"--context", e2e.Cluster().Hub().Context(),
			"--cluster-name", e2e.Cluster().Hub().Name(),
		)
		Expect(err).NotTo(HaveOccurred())
	})

	Context("join hub scenario with grpc", func() {
		var err error

		It("should managedCluster join with grpc", func(ctx SpecContext) {
			By("init hub")
			clusterAdm := e2e.Clusteradm()
			err = clusterAdm.Init(
				"--context", e2e.Cluster().Hub().Context(),
				"--registration-drivers", "csr,grpc",
				"--grpc-server", "cluster-manager-grpc-server.open-cluster-management-hub.svc:8090",
				"--feature-gates=ManagedClusterAutoApproval=true",
				"--auto-approved-grpc-identities", "system:serviceaccount:open-cluster-management:agent-registration-bootstrap",
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")
			util.WaitClusterManagerApplied(ctx, operatorClient, e2e)

			var clusterManager *operatorv1.ClusterManager
			Eventually(func() error {
				clusterManager, err = operatorClient.OperatorV1().ClusterManagers().Get(ctx,
					"cluster-manager", metav1.GetOptions{})
				return err
			}, time.Second*60, time.Second*2).Should(Succeed())

			Expect(len(clusterManager.Spec.RegistrationConfiguration.RegistrationDrivers)).To(
				Equal(2), "should have 2 registration drivers")

			Expect(clusterManager.Spec.ServerConfiguration.EndpointsExposure[0].Protocol).To(
				Equal("grpc"), "server config endpoint exposure protocol should be grpc")

			By(fmt.Sprintf("join hub as managedCluster %s with grpc", e2e.Cluster().Hub().Name()))
			err = e2e.Clusteradm().Join(
				"--context", e2e.Cluster().Hub().Context(),
				"--hub-token", clusterAdm.Result().Token(),
				"--hub-apiserver", clusterAdm.Result().Host(),
				"--registration-auth", operatorv1.GRPCAuthType,
				"--grpc-server", "cluster-manager-grpc-server.open-cluster-management-hub.svc:8090",
				"--cluster-name", e2e.Cluster().Hub().Name(),
				"--force-internal-endpoint-lookup",
				"--wait",
			)
			Expect(err).NotTo(HaveOccurred(), "managedCluster join error")

			By("wait for klusterlet CR to be created and verify grpc authType")

			var klusterlet *operatorv1.Klusterlet
			Eventually(func() error {
				klusterlet, err = operatorClient.OperatorV1().Klusterlets().Get(
					ctx, "klusterlet", metav1.GetOptions{})
				return err
			}, time.Second*60, time.Second*2).Should(Succeed())

			By("verify klusterlet has grpc authType in registrationConfiguration")
			Expect(klusterlet.Spec.RegistrationConfiguration).NotTo(BeNil())
			Expect(klusterlet.Spec.RegistrationConfiguration.RegistrationDriver).NotTo(BeNil())
			Expect(klusterlet.Spec.RegistrationConfiguration.RegistrationDriver.AuthType).To(
				Equal(operatorv1.GRPCAuthType), "klusterlet should have grpc authType")

			By(fmt.Sprintf("wait for cluster %s to become available", e2e.Cluster().Hub().Name()))
			Eventually(func() bool {
				managedCluster, err := clusterClient.ClusterV1().ManagedClusters().Get(
					ctx, e2e.Cluster().Hub().Name(), metav1.GetOptions{})
				if err != nil {
					return false
				}
				// Check if ManagedClusterConditionAvailable is true
				for _, condition := range managedCluster.Status.Conditions {
					if condition.Type == clusterapiv1.ManagedClusterConditionAvailable && condition.Status == metav1.ConditionTrue {
						return true
					}
				}
				return false
			}, time.Second*120, time.Second*2).Should(BeTrue(), "managedCluster should become available")
		})
	})
})
