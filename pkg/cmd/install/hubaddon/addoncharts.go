// Copyright Contributors to the Open Cluster Management project
package hubaddon

type AddonChart struct {
	ChartName    string   `json:"chartName"`
	Namespace    string   `json:"namespace"`
	CRDChartName string   `json:"crdChartName"`
	CRDs         []string `json:"crds"`
	Version      string   `json:"version"`
}

const (
	ChartRepoURL  = "https://open-cluster-management.io/helm-charts"
	chartRepoName = "ocm"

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

func GetAddonNames() []string {
	addonNames := make([]string, 0, len(AddonCharts))

	for addon := range AddonCharts {
		addonNames = append(addonNames, addon)
	}

	return addonNames
}
