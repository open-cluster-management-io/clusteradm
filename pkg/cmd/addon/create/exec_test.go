// Copyright Contributors to the Open Cluster Management project
package create

import (
	"fmt"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	addonapiv1alpha1 "open-cluster-management.io/api/addon/v1alpha1"
)

var _ = Describe("addon create", func() {

	var (
		suffix string
		err    error
	)

	BeforeEach(func() {
		suffix = rand.String(5)
	})

	streams := genericiooptions.IOStreams{In: os.Stdin, Out: os.Stdout, ErrOut: os.Stderr}

	Context("parsePlacementRef", func() {
		It("Should parse valid placement-ref correctly", func() {
			o := &Options{
				PlacementRef: "test-namespace/test-placement",
			}

			namespace, name, err := o.parsePlacementRef()
			Expect(err).ToNot(HaveOccurred())
			Expect(namespace).To(Equal("test-namespace"))
			Expect(name).To(Equal("test-placement"))
		})

		It("Should handle empty placement-ref", func() {
			o := &Options{
				PlacementRef: "",
			}

			namespace, name, err := o.parsePlacementRef()
			Expect(err).ToNot(HaveOccurred())
			Expect(namespace).To(Equal(""))
			Expect(name).To(Equal(""))
		})

		It("Should return error for invalid format (no slash)", func() {
			o := &Options{
				PlacementRef: "invalid-format",
			}

			_, _, err := o.parsePlacementRef()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("must be in the format 'namespace/name'"))
		})

		It("Should return error for invalid format (too many slashes)", func() {
			o := &Options{
				PlacementRef: "namespace/name/extra",
			}

			_, _, err := o.parsePlacementRef()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("must be in the format 'namespace/name'"))
		})

		It("Should return error for empty namespace", func() {
			o := &Options{
				PlacementRef: "/placement-name",
			}

			_, _, err := o.parsePlacementRef()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("namespace and name cannot be empty"))
		})

		It("Should return error for empty name", func() {
			o := &Options{
				PlacementRef: "namespace/",
			}

			_, _, err := o.parsePlacementRef()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("namespace and name cannot be empty"))
		})

		It("Should trim whitespace from namespace and name", func() {
			o := &Options{
				PlacementRef: " test-namespace / test-placement ",
			}

			namespace, name, err := o.parsePlacementRef()
			Expect(err).ToNot(HaveOccurred())
			Expect(namespace).To(Equal("test-namespace"))
			Expect(name).To(Equal("test-placement"))
		})
	})

	Context("newClusterManagementAddon", func() {
		It("Should create ClusterManagementAddOn with Manual install strategy when placement-ref is not provided", func() {
			// Create a temporary manifest file
			tmpFile, err := os.CreateTemp("", "manifest-*.yaml")
			Expect(err).ToNot(HaveOccurred())
			defer os.Remove(tmpFile.Name())

			manifestContent := `apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value`

			_, err = tmpFile.WriteString(manifestContent)
			Expect(err).ToNot(HaveOccurred())
			tmpFile.Close()

			o := &Options{
				Name:          fmt.Sprintf("test-addon-%s", suffix),
				Version:       "0.0.1",
				PlacementRef:  "",
				Labels:        []string{},
				FileNameFlags: genericclioptions.FileNameFlags{Filenames: &[]string{tmpFile.Name()}, Recursive: new(true)},
				Streams:       streams,
			}

			cma, err := newClusterManagementAddon(o)
			Expect(err).ToNot(HaveOccurred())
			Expect(cma.Spec.InstallStrategy.Type).To(Equal(addonapiv1alpha1.AddonInstallStrategyManual))
			Expect(cma.Spec.InstallStrategy.Placements).To(BeNil())
		})

		It("Should create ClusterManagementAddOn with Placements install strategy when placement-ref is provided", func() {
			// Create a temporary manifest file
			tmpFile, err := os.CreateTemp("", "manifest-*.yaml")
			Expect(err).ToNot(HaveOccurred())
			defer os.Remove(tmpFile.Name())

			manifestContent := `apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value`

			_, err = tmpFile.WriteString(manifestContent)
			Expect(err).ToNot(HaveOccurred())
			tmpFile.Close()

			placementNamespace := fmt.Sprintf("placement-ns-%s", suffix)
			placementName := fmt.Sprintf("placement-%s", suffix)

			o := &Options{
				Name:          fmt.Sprintf("test-addon-%s", suffix),
				Version:       "0.0.1",
				PlacementRef:  fmt.Sprintf("%s/%s", placementNamespace, placementName),
				Labels:        []string{},
				FileNameFlags: genericclioptions.FileNameFlags{Filenames: &[]string{tmpFile.Name()}, Recursive: new(true)},
				Streams:       streams,
			}

			cma, err := newClusterManagementAddon(o)
			Expect(err).ToNot(HaveOccurred())
			Expect(cma.Spec.InstallStrategy.Type).To(Equal(addonapiv1alpha1.AddonInstallStrategyPlacements))
			Expect(cma.Spec.InstallStrategy.Placements).To(HaveLen(1))
			Expect(cma.Spec.InstallStrategy.Placements[0].Namespace).To(Equal(placementNamespace))
			Expect(cma.Spec.InstallStrategy.Placements[0].Name).To(Equal(placementName))
		})

		It("Should return error when placement-ref format is invalid", func() {
			// Create a temporary manifest file
			tmpFile, err := os.CreateTemp("", "manifest-*.yaml")
			Expect(err).ToNot(HaveOccurred())
			defer os.Remove(tmpFile.Name())

			manifestContent := `apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value`

			_, err = tmpFile.WriteString(manifestContent)
			Expect(err).ToNot(HaveOccurred())
			tmpFile.Close()

			o := &Options{
				Name:          fmt.Sprintf("test-addon-%s", suffix),
				Version:       "0.0.1",
				PlacementRef:  "invalid-format-no-slash",
				Labels:        []string{},
				FileNameFlags: genericclioptions.FileNameFlags{Filenames: &[]string{tmpFile.Name()}, Recursive: new(true)},
				Streams:       streams,
			}

			_, err = newClusterManagementAddon(o)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("must be in the format 'namespace/name'"))
		})
	})

	Context("integration test with actual creation", func() {
		var addonName string

		AfterEach(func(ctx SpecContext) {
			// Clean up ClusterManagementAddOn
			if addonName != "" {
				err = addonClient.AddonV1alpha1().ClusterManagementAddOns().Delete(
					ctx, addonName, metav1.DeleteOptions{})
				if err != nil && !errors.IsNotFound(err) {
					Expect(err).ToNot(HaveOccurred())
				}
			}

			// Clean up AddOnTemplate
			if addonName != "" {
				templateName := fmt.Sprintf("%s-0.0.1", addonName)
				err = addonClient.AddonV1alpha1().AddOnTemplates().Delete(
					ctx, templateName, metav1.DeleteOptions{})
				if err != nil && !errors.IsNotFound(err) {
					Expect(err).ToNot(HaveOccurred())
				}
			}
		})

		It("Should create ClusterManagementAddOn with placement reference", func(ctx SpecContext) {
			addonName = fmt.Sprintf("test-addon-%s", suffix)
			placementNamespace := fmt.Sprintf("placement-ns-%s", suffix)
			placementName := fmt.Sprintf("placement-%s", suffix)

			// Create a temporary manifest file
			tmpFile, err := os.CreateTemp("", "manifest-*.yaml")
			Expect(err).ToNot(HaveOccurred())
			defer os.Remove(tmpFile.Name())

			manifestContent := `apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value`

			_, err = tmpFile.WriteString(manifestContent)
			Expect(err).ToNot(HaveOccurred())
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
			Expect(err).ToNot(HaveOccurred())

			// Verify ClusterManagementAddOn was created with correct install strategy
			cma, err := addonClient.AddonV1alpha1().ClusterManagementAddOns().Get(
				ctx, addonName, metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())
			Expect(cma.Spec.InstallStrategy.Type).To(Equal(addonapiv1alpha1.AddonInstallStrategyPlacements))
			Expect(cma.Spec.InstallStrategy.Placements).To(HaveLen(1))
			Expect(cma.Spec.InstallStrategy.Placements[0].Namespace).To(Equal(placementNamespace))
			Expect(cma.Spec.InstallStrategy.Placements[0].Name).To(Equal(placementName))

			// Verify AddOnTemplate was created
			templateName := fmt.Sprintf("%s-0.0.1", addonName)
			template, err := addonClient.AddonV1alpha1().AddOnTemplates().Get(
				ctx, templateName, metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())
			Expect(template.Spec.AddonName).To(Equal(addonName))
		})

		It("Should create ClusterManagementAddOn without placement reference", func(ctx SpecContext) {
			addonName = fmt.Sprintf("test-addon-no-placement-%s", suffix)

			// Create a temporary manifest file
			tmpFile, err := os.CreateTemp("", "manifest-*.yaml")
			Expect(err).ToNot(HaveOccurred())
			defer os.Remove(tmpFile.Name())

			manifestContent := `apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value`

			_, err = tmpFile.WriteString(manifestContent)
			Expect(err).ToNot(HaveOccurred())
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
			Expect(err).ToNot(HaveOccurred())

			// Verify ClusterManagementAddOn was created with Manual install strategy
			cma, err := addonClient.AddonV1alpha1().ClusterManagementAddOns().Get(
				ctx, addonName, metav1.GetOptions{})
			Expect(err).ToNot(HaveOccurred())
			Expect(cma.Spec.InstallStrategy.Type).To(Equal(addonapiv1alpha1.AddonInstallStrategyManual))
			Expect(cma.Spec.InstallStrategy.Placements).To(BeNil())
		})
	})
})
