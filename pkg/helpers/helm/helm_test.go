// Copyright Contributors to the Open Cluster Management project
package helm

import (
	"encoding/base64"
	"fmt"
	"io"
	"testing"

	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/kube"
	kubefake "helm.sh/helm/v3/pkg/kube/fake"
	"helm.sh/helm/v3/pkg/release"
	"helm.sh/helm/v3/pkg/storage"
	"helm.sh/helm/v3/pkg/storage/driver"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/client-go/kubernetes/fake"
)

// Namespaced objects that omit metadata.namespace are created with kube.Client.Namespace.
// That must be the install namespace, not the namespace reported by the kubeconfig getter.
func TestInitActionConfigSetsKubeClientNamespace(t *testing.T) {
	const kubeconfigNamespace = "default"
	const installNamespace = "open-cluster-management"

	t.Setenv("HELM_DRIVER", "memory")

	kubeconfigNS := kubeconfigNamespace
	getter := genericclioptions.NewConfigFlags(false)
	getter.Namespace = &kubeconfigNS

	h := &Helm{
		settings:         cli.New(),
		restClientGetter: getter,
	}
	h.WithNamespace(installNamespace)

	cfg, err := h.initActionConfig()
	if err != nil {
		t.Fatal(err)
	}
	kc, ok := cfg.KubeClient.(*kube.Client)
	if !ok {
		t.Fatalf("KubeClient type = %T, want *kube.Client", cfg.KubeClient)
	}
	if kc.Namespace != installNamespace {
		t.Errorf("kube client namespace = %q, want %q", kc.Namespace, installNamespace)
	}

	got, _, err := getter.ToRawKubeConfigLoader().Namespace()
	if err != nil {
		t.Fatal(err)
	}
	if got != kubeconfigNamespace {
		t.Errorf("kubeconfig namespace = %q, want %q", got, kubeconfigNamespace)
	}
}

func TestReleaseStatus(t *testing.T) {
	const name = "test-release"
	tests := []struct {
		name      string
		revisions []release.Status
		want      release.Status
	}{
		{name: "no release", want: ""},
		{name: "deployed", revisions: []release.Status{release.StatusDeployed}, want: release.StatusDeployed},
		{name: "failed install", revisions: []release.Status{release.StatusFailed}, want: release.StatusFailed},
		{
			name:      "latest revision wins",
			revisions: []release.Status{release.StatusSuperseded, release.StatusFailed},
			want:      release.StatusFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &action.Configuration{
				Releases:   storage.Init(driver.NewMemory()),
				KubeClient: &kubefake.PrintingKubeClient{Out: io.Discard},
				Log:        func(string, ...interface{}) {},
			}
			for i, status := range tt.revisions {
				rel := &release.Release{Name: name, Version: i + 1, Info: &release.Info{Status: status}}
				if err := cfg.Releases.Create(rel); err != nil {
					t.Fatal(err)
				}
			}

			got, err := getLatestRelease(cfg, name)
			if err != nil {
				t.Fatal(err)
			}
			status := release.Status("")
			if got != nil {
				status = got.Info.Status
			}
			if status != tt.want {
				t.Errorf("getLatestRelease() = %q, want %q", status, tt.want)
			}
		})
	}
}

// The release name is taken, but Helm cannot give a status for it.
func TestReleaseStatusUnreadableHistory(t *testing.T) {
	const name = "test-release"
	tests := []struct {
		name string
		data string
	}{
		// Helm skips Secrets it cannot decode and returns an empty history.
		{name: "undecodable", data: "not a release"},
		{name: "no info", data: base64.StdEncoding.EncodeToString([]byte(`{"name":"test-release","version":1}`))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "sh.helm.release.v1." + name + ".v1",
					Namespace: "default",
					Labels:    map[string]string{"owner": "helm", "name": name},
				},
				Data: map[string][]byte{"release": []byte(tt.data)},
			}
			cfg := &action.Configuration{
				Releases:   storage.Init(driver.NewSecrets(fake.NewClientset(secret).CoreV1().Secrets("default"))),
				KubeClient: &kubefake.PrintingKubeClient{Out: io.Discard},
				Log:        func(string, ...interface{}) {},
			}

			if _, err := getLatestRelease(cfg, name); err == nil {
				t.Fatal("expected an error for a release without a readable revision")
			}
		})
	}
}

func TestGetRelease(t *testing.T) {
	const (
		name = "test-release"
		cmd  = "hubaddon"
	)
	refuse := fmt.Sprintf(
		releaseLabelMissing,
		name, ReleaseLabel, cmd,
	)
	deployed := func(releaseName string, version int, labels map[string]string) *release.Release {
		return &release.Release{
			Name:    releaseName,
			Version: version,
			Info:    &release.Info{Status: release.StatusDeployed},
			Labels:  labels,
		}
	}

	tests := []struct {
		name     string
		releases []*release.Release
		wantErr  string
	}{
		{name: "no releases"},
		{
			name: "unrelated release is ignored",
			releases: []*release.Release{
				deployed("other-release", 1, map[string]string{ReleaseLabel: "init"}),
			},
		},
		{
			name: "matching label",
			releases: []*release.Release{
				deployed("other-release", 1, map[string]string{ReleaseLabel: "init"}),
				deployed(name, 1, map[string]string{ReleaseLabel: cmd}),
			},
		},
		{
			name: "label does not match",
			releases: []*release.Release{
				deployed(name, 1, map[string]string{ReleaseLabel: "init"}),
			},
			wantErr: refuse,
		},
		{
			name: "release has no labels",
			releases: []*release.Release{
				deployed(name, 1, nil),
			},
			wantErr: refuse,
		},
		{
			name: "failed release with a different label is refused",
			releases: []*release.Release{{
				Name:    name,
				Version: 1,
				Info:    &release.Info{Status: release.StatusFailed},
				Labels:  map[string]string{ReleaseLabel: "init"},
			}},
			wantErr: refuse,
		},
		{
			name: "latest revision label is checked",
			releases: []*release.Release{
				deployed(name, 1, map[string]string{ReleaseLabel: cmd}),
				deployed(name, 2, map[string]string{ReleaseLabel: "init"}),
			},
			wantErr: refuse,
		},
		{
			name: "older mismatched revision is ignored",
			releases: []*release.Release{
				deployed(name, 1, map[string]string{ReleaseLabel: "init"}),
				deployed(name, 2, map[string]string{ReleaseLabel: cmd}),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &action.Configuration{
				Releases:   storage.Init(driver.NewMemory()),
				KubeClient: &kubefake.PrintingKubeClient{Out: io.Discard},
				Log:        func(string, ...interface{}) {},
			}
			for _, rel := range tt.releases {
				if err := cfg.Releases.Create(rel); err != nil {
					t.Fatal(err)
				}
			}

			h := &Helm{labels: map[string]string{ReleaseLabel: cmd}}
			err := h.validateRelease(cfg, name)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("validateRelease() error = %v", err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("validateRelease() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
