// Copyright Contributors to the Open Cluster Management project
package work

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	clusterclientset "open-cluster-management.io/api/client/cluster/clientset/versioned"
	workclient "open-cluster-management.io/api/client/work/clientset/versioned"
	workapiv1 "open-cluster-management.io/api/work/v1"

	"open-cluster-management.io/clusteradm/pkg/helpers/printer"
)

func (o *Options) complete(_ *cobra.Command, args []string) (err error) {
	if len(args) > 1 {
		return fmt.Errorf("can only specify one manifestwork")
	}

	if len(args) == 1 {
		o.workName = args[0]
	}

	o.printer.Complete()

	return nil
}

func (o *Options) validate() (err error) {
	if err := o.ClusteradmFlags.ValidateHub(); err != nil {
		return err
	}

	if err := o.ClusterOption.Validate(); err != nil {
		return err
	}
	if err := o.printer.Validate(); err != nil {
		return err
	}

	return nil
}

func (o *Options) run(ctx context.Context) (err error) {
	restConfig, err := o.ClusteradmFlags.KubectlFactory.ToRESTConfig()
	if err != nil {
		return err
	}
	clusterClient, err := clusterclientset.NewForConfig(restConfig)
	if err != nil {
		return err
	}
	workClient, err := workclient.NewForConfig(restConfig)
	if err != nil {
		return err
	}

	clusters := o.ClusterOption.AllClusters()

	workList := &workapiv1.ManifestWorkList{Items: []workapiv1.ManifestWork{}}
	for cluster := range clusters {
		_, err = clusterClient.ClusterV1().ManagedClusters().Get(ctx, cluster, metav1.GetOptions{})
		if err != nil {
			return err
		}

		listOpts := metav1.ListOptions{}
		if len(o.workName) > 0 {
			listOpts.FieldSelector = fmt.Sprintf("metadata.name=%s", o.workName)
		}
		works, err := workClient.WorkV1().ManifestWorks(cluster).List(ctx, listOpts)
		if err != nil {
			return err
		}
		workList.Items = append(workList.Items, works.Items...)
	}

	o.printer.WithTreeConverter(o.convertToTree).WithTableConverter(o.convertToTable)

	return o.printer.Print(o.Streams, workList)
}

func (o *Options) convertToTree(obj runtime.Object, tree *printer.TreePrinter) (*printer.TreePrinter, error) {
	if workList, ok := obj.(*workapiv1.ManifestWorkList); ok {
		for _, work := range workList.Items {
			cluster, number, applied, available := getFields(work)
			mp := make(map[string]interface{})
			mp[".Number of Manifests"] = number
			mp[".Applied"] = applied
			mp[".Available"] = available
			tree.AddFileds(fmt.Sprintf("%s.%s", cluster, work.Name), &mp)
			workStatus := printer.WorkDetails(".Resources", &work)
			tree.AddFileds(fmt.Sprintf("%s.%s", cluster, work.Name), &workStatus)
		}
	}
	return tree, nil
}

func (o *Options) convertToTable(obj runtime.Object) (*metav1.Table, error) {
	table := &metav1.Table{
		ColumnDefinitions: []metav1.TableColumnDefinition{
			{Name: "Name", Type: "string"},
			{Name: "Cluster", Type: "string"},
			{Name: "Number Of Manifests", Type: "integer"},
			{Name: "Applied", Type: "string"},
			{Name: "Available", Type: "string"},
		},
		Rows: []metav1.TableRow{},
	}

	if workList, ok := obj.(*workapiv1.ManifestWorkList); ok {
		for _, work := range workList.Items {
			cluster, number, applied, available := getFields(work)
			row := metav1.TableRow{
				Cells:  []interface{}{work.Name, cluster, number, applied, available},
				Object: runtime.RawExtension{Object: &work},
			}

			table.Rows = append(table.Rows, row)
		}
	}

	return table, nil
}

func getFields(work workapiv1.ManifestWork) (cluster string, number int, applied, available string) {
	cluster = work.Namespace
	number = len(work.Spec.Workload.Manifests)

	appliedCond := meta.FindStatusCondition(work.Status.Conditions, workapiv1.WorkApplied)
	if appliedCond != nil {
		applied = string(appliedCond.Status)
	}

	availableCond := meta.FindStatusCondition(work.Status.Conditions, workapiv1.WorkAvailable)
	if availableCond != nil {
		available = string(availableCond.Status)
	}

	return
}
