// Copyright Contributors to the Open Cluster Management project
package enable

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"open-cluster-management.io/clusteradm/pkg/helpers/reader"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/klog/v2"

	addonv1beta1 "open-cluster-management.io/api/addon/v1beta1"
	addonclientset "open-cluster-management.io/api/client/addon/clientset/versioned"
	clusterclientset "open-cluster-management.io/api/client/cluster/clientset/versioned"
	"open-cluster-management.io/clusteradm/pkg/helpers/parse"
)

const (
	defaultAddonInstallNamespace  = "open-cluster-management-agent-addon"
	addOnDeploymentConfigResource = "addondeploymentconfigs"
)

type ClusterAddonInfo struct {
	ClusterName string
	NameSpace   string
	AddonName   string
	Annotations map[string]string
}

// applyConfigFileAndBuildReferences reads the config file, applies the resources to the cluster,
// and builds AddOnConfig references from the applied resources
func applyConfigFileAndBuildReferences(o *Options) ([]addonv1beta1.AddOnConfig, error) {
	if o.ConfigFile == "" {
		return nil, nil
	}

	// Read the config file
	data, err := os.ReadFile(o.ConfigFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", o.ConfigFile, err)
	}

	yamlReader := yaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(data)))
	var rawResources [][]byte

	for {
		doc, err := yamlReader.Read()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("failed to parse config file %s: %w", o.ConfigFile, err)
		}
		if len(bytes.TrimSpace(doc)) == 0 {
			continue
		}
		rawResources = append(rawResources, doc)
	}

	if len(rawResources) == 0 {
		return nil, nil
	}

	// Apply the resources to the cluster using ResourceReader
	r := reader.NewResourceReader(o.ClusteradmFlags.KubectlFactory, o.ClusteradmFlags.DryRun, o.Streams)
	if err := r.ApplyRaw(rawResources); err != nil {
		return nil, fmt.Errorf("failed to apply config resources: %w", err)
	}

	// Parse each applied resource to build AddOnConfig references
	var configs []addonv1beta1.AddOnConfig
	restMapper, err := o.ClusteradmFlags.KubectlFactory.ToRESTMapper()
	if err != nil {
		return nil, fmt.Errorf("failed to get REST mapper: %w", err)
	}

	for _, rawResource := range rawResources {
		// Decode the YAML to unstructured object
		obj := &unstructured.Unstructured{}
		decoder := yaml.NewYAMLOrJSONDecoder(strings.NewReader(string(rawResource)), 4096)
		if err := decoder.Decode(obj); err != nil {
			klog.Warningf("failed to decode resource: %v", err)
			continue
		}

		if obj.GetKind() == "" {
			continue
		}

		// Get the GVK from the object
		gvk := obj.GroupVersionKind()

		// Use REST mapper to get the resource name (plural form)
		mapping, err := restMapper.RESTMapping(gvk.GroupKind(), gvk.Version)
		if err != nil {
			klog.Warningf("failed to get REST mapping for %s: %v", gvk.String(), err)
			continue
		}

		// Build AddOnConfig
		config := addonv1beta1.AddOnConfig{
			ConfigGroupResource: addonv1beta1.ConfigGroupResource{
				Group:    gvk.Group,
				Resource: mapping.Resource.Resource,
			},
			ConfigReferent: addonv1beta1.ConfigReferent{
				Namespace: obj.GetNamespace(),
				Name:      obj.GetName(),
			},
		}

		configs = append(configs, config)
	}

	return configs, nil
}

func NewClusterAddonInfo(cn string, o *Options, an string, configs []addonv1beta1.AddOnConfig) (*addonv1beta1.ManagedClusterAddOn, error) {
	// Parse provided annotations
	annos := map[string]string{}
	for _, annoString := range o.Annotate {
		annoSlice := strings.Split(annoString, "=")
		if len(annoSlice) != 2 {
			return nil,
				fmt.Errorf("error parsing annotation '%s'. Expected to be of the form: key=value", annoString)
		}
		annos[annoSlice[0]] = annoSlice[1]
	}

	// Parse provided labels
	labels, err := parse.ParseLabels(o.Labels)
	if err != nil {
		return nil, err
	}

	// Helm-style addon-framework controllers still read this annotation.
	// Addon-manager template add-ons ignore it and use AddOnDeploymentConfig.
	if o.customInstallNamespace() {
		annos[addonv1beta1.InstallNamespaceAnnotation] = o.Namespace
	}

	return &addonv1beta1.ManagedClusterAddOn{
		ObjectMeta: metav1.ObjectMeta{
			Name:        an,
			Namespace:   cn,
			Annotations: annos,
			Labels:      labels,
		},
		Spec: addonv1beta1.ManagedClusterAddOnSpec{
			Configs: configs,
		},
	}, nil
}

func (o *Options) complete(_ *cobra.Command, _ []string) (err error) {
	klog.V(1).InfoS("enable options:", "dry-run", o.ClusteradmFlags.DryRun, "names", o.Names, "clusters", o.ClusterOptions.AllClusters(), "output-file", o.OutputFile)

	return nil
}

func (o *Options) Validate() (err error) {
	err = o.ClusteradmFlags.ValidateHub()
	if err != nil {
		return err
	}

	if len(o.Names) == 0 {
		return fmt.Errorf("names is missing")
	}

	if err := o.ClusterOptions.Validate(); err != nil {
		return err
	}

	return nil
}

func (o *Options) Run(ctx context.Context) error {
	addons := sets.NewString(o.Names...)
	clusters := o.ClusterOptions.AllClusters()

	klog.V(3).InfoS("values:", "addon", addons, "clusters", clusters)

	restConfig, err := o.ClusteradmFlags.KubectlFactory.ToRESTConfig()
	if err != nil {
		return err
	}
	clusterClient, err := clusterclientset.NewForConfig(restConfig)
	if err != nil {
		return err
	}

	addonClient, err := addonclientset.NewForConfig(restConfig)
	if err != nil {
		return err
	}

	return o.runWithClient(ctx, clusterClient, addonClient, addons.List(), clusters.UnsortedList())
}

func (o *Options) runWithClient(
	ctx context.Context,
	clusterClient clusterclientset.Interface,
	addonClient addonclientset.Interface,
	addons []string,
	clusters []string) error {

	for _, clusterName := range clusters {
		_, err := clusterClient.ClusterV1().ManagedClusters().Get(ctx,
			clusterName,
			metav1.GetOptions{})
		if err != nil {
			return err
		}
	}

	// Apply config file and build AddOnConfig references once for all addons
	configs, err := applyConfigFileAndBuildReferences(o)
	if err != nil {
		return err
	}

	for _, addon := range addons {
		_, err := addonClient.AddonV1alpha1().ClusterManagementAddOns().Get(ctx, addon, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return fmt.Errorf("enabling the unknown addon %s is not supported", addon)
			}
			return err
		}

		for _, clusterName := range clusters {
			clusterConfigs, ownedConfig, err := o.ensureInstallNamespaceConfig(ctx, addonClient, clusterName, addon, configs)
			if err != nil {
				return err
			}
			cai, err := NewClusterAddonInfo(clusterName, o, addon, clusterConfigs)
			if err != nil {
				return err
			}
			err = ApplyAddon(ctx, addonClient, cai)
			if err != nil {
				return err
			}
			if ownedConfig {
				mca, err := addonClient.AddonV1beta1().ManagedClusterAddOns(clusterName).Get(ctx, addon, metav1.GetOptions{})
				if err != nil {
					return err
				}
				if err := setInstallNamespaceConfigOwner(ctx, addonClient, mca); err != nil {
					return err
				}
			}

			_, _ = fmt.Fprintf(o.Streams.Out, "Deploying %s add-on to namespaces %s of managed cluster: %s.\n",
				addon, o.Namespace, clusterName)
		}
	}

	return nil
}

func ApplyAddon(ctx context.Context, addonClient addonclientset.Interface, addon *addonv1beta1.ManagedClusterAddOn) error {
	originalAddon, err := addonClient.AddonV1beta1().ManagedClusterAddOns(addon.Namespace).Get(ctx, addon.Name, metav1.GetOptions{})
	if errors.IsNotFound(err) {
		_, err := addonClient.AddonV1beta1().ManagedClusterAddOns(addon.Namespace).Create(ctx, addon, metav1.CreateOptions{})
		return err
	}
	if err != nil {
		return err
	}

	originalAddon.Annotations = addon.Annotations
	originalAddon.Labels = addon.Labels
	if addon.Spec.Configs != nil {
		originalAddon.Spec.Configs = addon.Spec.Configs
	}
	_, err = addonClient.AddonV1beta1().ManagedClusterAddOns(addon.Namespace).Update(ctx, originalAddon, metav1.UpdateOptions{})
	return err
}

func (o *Options) customInstallNamespace() bool {
	return o.Namespace != "" && o.Namespace != defaultAddonInstallNamespace
}

func installNamespaceConfigName(addonName string) string {
	return addonName + "-deploy-config"
}

func isAddOnDeploymentConfig(config addonv1beta1.AddOnConfig) bool {
	return config.Group == addonv1beta1.GroupName && config.Resource == addOnDeploymentConfigResource
}

// lastAddOnDeploymentConfig returns the last AddOnDeploymentConfig reference.
// The addon manager uses the highest-index config of a given type.
func lastAddOnDeploymentConfig(configs []addonv1beta1.AddOnConfig) (addonv1beta1.AddOnConfig, bool) {
	var found addonv1beta1.AddOnConfig
	ok := false
	for _, config := range configs {
		if isAddOnDeploymentConfig(config) {
			found = config
			ok = true
		}
	}
	return found, ok
}

// ensureInstallNamespaceConfig publishes --namespace on the AddOnDeploymentConfig
// the addon manager will use. A config from --config-file is updated in place so
// a second object does not hide its other settings. The bool reports whether
// clusteradm created the config and should own it.
func (o *Options) ensureInstallNamespaceConfig(
	ctx context.Context,
	addonClient addonclientset.Interface,
	clusterName, addonName string,
	configs []addonv1beta1.AddOnConfig,
) ([]addonv1beta1.AddOnConfig, bool, error) {
	if !o.customInstallNamespace() {
		return configs, false, nil
	}

	if ref, ok := lastAddOnDeploymentConfig(configs); ok {
		if err := o.applyAgentInstallNamespace(ctx, addonClient, ref.Namespace, ref.Name, false); err != nil {
			return nil, false, err
		}
		return configs, false, nil
	}

	name := installNamespaceConfigName(addonName)
	if err := o.applyAgentInstallNamespace(ctx, addonClient, clusterName, name, true); err != nil {
		return nil, false, err
	}

	configs = append(append([]addonv1beta1.AddOnConfig{}, configs...), addonv1beta1.AddOnConfig{
		ConfigGroupResource: addonv1beta1.ConfigGroupResource{
			Group:    addonv1beta1.GroupName,
			Resource: addOnDeploymentConfigResource,
		},
		ConfigReferent: addonv1beta1.ConfigReferent{
			Namespace: clusterName,
			Name:      name,
		},
	})
	return configs, true, nil
}

func (o *Options) applyAgentInstallNamespace(
	ctx context.Context,
	addonClient addonclientset.Interface,
	namespace, name string,
	createIfMissing bool,
) error {
	client := addonClient.AddonV1beta1().AddOnDeploymentConfigs(namespace)
	existing, err := client.Get(ctx, name, metav1.GetOptions{})
	if errors.IsNotFound(err) {
		if !createIfMissing {
			return fmt.Errorf("addondeploymentconfig %s/%s not found", namespace, name)
		}
		_, err = client.Create(ctx, &addonv1beta1.AddOnDeploymentConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
			},
			Spec: addonv1beta1.AddOnDeploymentConfigSpec{
				AgentInstallNamespace: o.Namespace,
			},
		}, metav1.CreateOptions{})
		if err == nil || !errors.IsAlreadyExists(err) {
			if err != nil {
				return fmt.Errorf("failed to create addondeploymentconfig %s/%s: %w", namespace, name, err)
			}
			return nil
		}
		existing, err = client.Get(ctx, name, metav1.GetOptions{})
	}
	if err != nil {
		return fmt.Errorf("failed to get addondeploymentconfig %s/%s: %w", namespace, name, err)
	}
	if existing.Spec.AgentInstallNamespace == o.Namespace {
		return nil
	}
	existing.Spec.AgentInstallNamespace = o.Namespace
	if _, err := client.Update(ctx, existing, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("failed to update addondeploymentconfig %s/%s: %w", namespace, name, err)
	}
	return nil
}

// setInstallNamespaceConfigOwner points the config clusteradm created at the
// ManagedClusterAddOn so deleting the add-on garbage-collects the config.
// The reference is not a controller reference; the ClusterManagementAddOn owns the add-on.
func setInstallNamespaceConfigOwner(
	ctx context.Context,
	addonClient addonclientset.Interface,
	mca *addonv1beta1.ManagedClusterAddOn,
) error {
	name := installNamespaceConfigName(mca.Name)
	client := addonClient.AddonV1beta1().AddOnDeploymentConfigs(mca.Namespace)
	config, err := client.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get addondeploymentconfig %s/%s: %w", mca.Namespace, name, err)
	}

	ref := metav1.OwnerReference{
		APIVersion: addonv1beta1.GroupVersion.String(),
		Kind:       "ManagedClusterAddOn",
		Name:       mca.Name,
		UID:        mca.UID,
	}
	refs, changed := ownerRefsWith(config.OwnerReferences, ref)
	if !changed {
		return nil
	}
	config.OwnerReferences = refs
	if _, err := client.Update(ctx, config, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("failed to set ownerRef on addondeploymentconfig %s/%s: %w", mca.Namespace, name, err)
	}
	return nil
}

func ownerRefsWith(existing []metav1.OwnerReference, ref metav1.OwnerReference) ([]metav1.OwnerReference, bool) {
	refs := make([]metav1.OwnerReference, 0, len(existing)+1)
	found := false
	changed := false
	for _, current := range existing {
		if current.APIVersion == ref.APIVersion && current.Kind == ref.Kind && current.Name == ref.Name {
			if current.UID == ref.UID {
				found = true
				refs = append(refs, current)
				continue
			}
			changed = true
			continue
		}
		refs = append(refs, current)
	}
	if !found {
		refs = append(refs, ref)
		changed = true
	}
	return refs, changed
}
