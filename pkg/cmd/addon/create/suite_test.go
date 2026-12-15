// Copyright Contributors to the Open Cluster Management project
package create

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestAddonCreate(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Create Addons Suite")
}
