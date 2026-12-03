// Copyright Contributors to the Open Cluster Management project

package clusteradme2e

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"open-cluster-management.io/clusteradm/test/e2e/util"
)

var _ = Describe("test clusteradm with bootstrap token in singleton mode", Label("init"), func() {
	BeforeEach(func(ctx SpecContext) {
		By("clear e2e environment...")
		err := e2e.ClearEnv(ctx)
		Expect(err).NotTo(HaveOccurred())
	})

	Context("init cluster manager", func() {

		It("should init multiple times with different flags", func(ctx SpecContext) {
			By("init hub with bootstrap token")
			err := e2e.Clusteradm().Init(
				"--use-bootstrap-token",
				"--context", e2e.Cluster().Hub().Context(),
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

			cm, err := operatorClient.OperatorV1().ClusterManagers().Get(ctx, "cluster-manager", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())

			util.WaitClusterManagerApplied(ctx, operatorClient, e2e)

			// 2 featureGates: DefaultClusterSet and ResourceCleanup
			Expect(len(cm.Spec.RegistrationConfiguration.FeatureGates)).Should(Equal(2))

			err = e2e.Clusteradm().Init(
				"--use-bootstrap-token",
				"--context", e2e.Cluster().Hub().Context(),
				"--registration-drivers=awsirsa",
				"--hub-cluster-arn=arn:aws:eks:us-west-2:123456789012:cluster/hub-cluster1",
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

			cm, err = operatorClient.OperatorV1().ClusterManagers().Get(ctx, "cluster-manager", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			// Ensure that when only awsirsa is passed as registration-drivers only awsirsa driver is available
			Expect(len(cm.Spec.RegistrationConfiguration.RegistrationDrivers)).Should(Equal(1))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AuthType).Should(Equal("awsirsa"))

			err = e2e.Clusteradm().Init(
				"--use-bootstrap-token",
				"--context", e2e.Cluster().Hub().Context(),
				"--registration-drivers=awsirsa,csr",
				"--hub-cluster-arn=arn:aws:eks:us-west-2:123456789012:cluster/hub-cluster1",
				"--aws-resource-tags=product:v1:tenant:app-name=My-App,product:v1:tenant:created-by=Team-1",
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

			cm, err = operatorClient.OperatorV1().ClusterManagers().Get(ctx, "cluster-manager", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			// Ensure that awsirsa and csr is passed as registration-drivers both the values are set.
			Expect(len(cm.Spec.RegistrationConfiguration.RegistrationDrivers)).Should(Equal(2))

			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AuthType).Should(Equal("awsirsa"))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.HubClusterArn).
				Should(Equal("arn:aws:eks:us-west-2:123456789012:cluster/hub-cluster1"))
			Expect(len(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.Tags)).Should(Equal(2))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.Tags).
				Should(ContainElement("product:v1:tenant:app-name=My-App"))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.Tags).
				Should(ContainElement("product:v1:tenant:created-by=Team-1"))

			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[1].AuthType).Should(Equal("csr"))

			err = e2e.Clusteradm().Init(
				"--use-bootstrap-token",
				"--context", e2e.Cluster().Hub().Context(),
				"--registration-drivers=awsirsa,csr",
				"--hub-cluster-arn=arn:aws:eks:us-west-2:123456789012:cluster/hub-cluster1",
				"--feature-gates=ManagedClusterAutoApproval=true",
				"--auto-approved-csr-identities=user1,user2",
				"--auto-approved-arn-patterns=arn:aws:eks:us-west-2:123456789013:cluster/.*,arn:aws:eks:us-west-2:123456789012:cluster/.*",
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")
			cm, err = operatorClient.OperatorV1().ClusterManagers().Get(ctx, "cluster-manager", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			// Ensure that the auto approval identities contain user for CSR and pattern for AWS
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AuthType).Should(Equal("awsirsa"))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.HubClusterArn).
				Should(Equal("arn:aws:eks:us-west-2:123456789012:cluster/hub-cluster1"))
			Expect(len(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.AutoApprovedIdentities)).Should(Equal(2))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.AutoApprovedIdentities).
				Should(ContainElement("arn:aws:eks:us-west-2:123456789013:cluster/.*"))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[0].AwsIrsa.AutoApprovedIdentities).
				Should(ContainElement("arn:aws:eks:us-west-2:123456789012:cluster/.*"))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[1].AuthType).Should(Equal("csr"))
			Expect(len(cm.Spec.RegistrationConfiguration.RegistrationDrivers[1].CSR.AutoApprovedIdentities)).Should(Equal(2))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[1].CSR.AutoApprovedIdentities).
				Should(ContainElement("user1"))
			Expect(cm.Spec.RegistrationConfiguration.RegistrationDrivers[1].CSR.AutoApprovedIdentities).
				Should(ContainElement("user2"))

			err = e2e.Clusteradm().Init(
				"--use-bootstrap-token",
				"--context", e2e.Cluster().Hub().Context(),
				"--feature-gates=ManagedClusterAutoApproval=true",
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")
			cm, err = operatorClient.OperatorV1().ClusterManagers().Get(ctx, "cluster-manager", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			// 3 featureGates: ManagedClusterAutoApproval, DefaultClusterSet and ResourceCleanup
			Expect(len(cm.Spec.RegistrationConfiguration.FeatureGates)).Should(Equal(3))

			Eventually(func() error {
				return util.ValidateImagePullSecret(ctx, kubeClient, "e30=",
					"open-cluster-management")
			}, time.Second*120, time.Second*2).ShouldNot(HaveOccurred())

			// set image-pull-credential
			encodedString := util.NewTestImagePullCredentialFile("config.json")
			err = e2e.Clusteradm().Init(
				"--use-bootstrap-token",
				"--context", e2e.Cluster().Hub().Context(),
				"--feature-gates=ManagedClusterAutoApproval=true",
				"--image-pull-credential-file=./config.json",
			)
			Expect(err).NotTo(HaveOccurred(), "clusteradm init error")

			util.CleanupTestImagePullCredentialFile("config.json")
			Eventually(func() error {
				return util.ValidateImagePullSecret(ctx, kubeClient, encodedString,
					"open-cluster-management")
			}, time.Second*120, time.Second*2).ShouldNot(HaveOccurred())
		})
	})
})
