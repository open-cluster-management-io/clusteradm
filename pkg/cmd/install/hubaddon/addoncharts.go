// Copyright Contributors to the Open Cluster Management project
package hubaddon

type AddonChart struct {
	ChartName    string
	Namespace    string
	CRDChartName string
	CRDs         []string
	Version      string
}

const (
	url      = "https://open-cluster-management.io/helm-charts"
	repoName = "ocm"

	ArgocdAddonName          = "argocd"
	DeprecatedArgocdAgent    = "argocd-agent"
	ArgocdAgentAddonName     = "argocd-agent-addon"
	PolicyFrameworkAddonName = "governance-policy-framework"
)

var AddonCharts = map[string]AddonChart{
	// ArgoCD Addons
	ArgocdAddonName: {
		ChartName: "argocd-pull-integration",
		Namespace: "argocd",
	},
	// ArgoCD Agent Addons
	ArgocdAgentAddonName: {
		ChartName:    ArgocdAgentAddonName,
		CRDChartName: ArgocdAgentAddonName + "-crds",
		CRDs: []string{
			"argocds.argoproj.io",
			"gitopsclusters.apps.open-cluster-management.io",
		},
		Namespace: "argocd",
	},
	// Policy Framework Addons
	PolicyFrameworkAddonName: {},
}
