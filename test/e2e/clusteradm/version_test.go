// Copyright Contributors to the Open Cluster Management project
package clusteradme2e

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("test clusteradm version", Label("version"), func() {
	var err error

	It("check clusteradm version", func() {
		err = e2e.Clusteradm().Version()
		Expect(err).NotTo(HaveOccurred(), "clusteradm version check error")
	})
})
