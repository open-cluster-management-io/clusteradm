// Copyright Contributors to the Open Cluster Management project
package hubaddon

type AddonChart struct {
	ChartName    string
	Namespace    string
	CRDChartName string
	CRDs         []string
}

const (
	ArgocdAddonName          = "argocd"
	DeprecatedArgocdAgent    = "argocd-agent"
	ArgocdAgentAddonName     = "argocd-agent-addon"
	PolicyFrameworkAddonName = "governance-policy-framework"
)

var AddonCharts = map[string][]AddonChart{
	// ArgoCD Addons
	ArgocdAddonName: {{
		ChartName: "argocd-pull-integration",
		Namespace: "argocd",
	}},
	// ArgoCD Agent Addons
	ArgocdAgentAddonName: {{
		ChartName:    ArgocdAgentAddonName,
		CRDChartName: ArgocdAgentAddonName + "-crds",
		CRDs: []string{
			"argocds.argoproj.io",
			"gitopsclusters.apps.open-cluster-management.io",
		},
		Namespace: "argocd",
	}},
	// Policy Framework Addons
	PolicyFrameworkAddonName: {{
		ChartName: "governance-policy-propagator",
		Namespace: "open-cluster-management",
	}, {
		ChartName: "governance-policy-addon-controller",
		Namespace: "open-cluster-management",
	}},
}
