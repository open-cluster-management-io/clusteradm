// Copyright Contributors to the Open Cluster Management project
package helm

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"github.com/pkg/errors"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v2"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/cli/values"
	"helm.sh/helm/v3/pkg/downloader"
	"helm.sh/helm/v3/pkg/getter"
	"helm.sh/helm/v3/pkg/kube"
	"helm.sh/helm/v3/pkg/release"
	"helm.sh/helm/v3/pkg/releaseutil"
	"helm.sh/helm/v3/pkg/repo"
	"helm.sh/helm/v3/pkg/storage/driver"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/cli-runtime/pkg/genericiooptions"
	"k8s.io/klog/v2"

	genericclioptionsclusteradm "open-cluster-management.io/clusteradm/pkg/genericclioptions"
)

const (
	HelmFlagSetAnnotation = "HelmSet"
	ReleaseLabel          = "clusteradm.open-cluster-management.io/cmd"
	releaseLabelMissing   = "release %s is missing expected label %s=%s"
)

type Helm struct {
	settings         *cli.EnvSettings
	values           *values.Options
	labels           map[string]string
	createNamespace  bool
	clusteradmFlags  *genericclioptionsclusteradm.ClusteradmFlags
	restClientGetter genericclioptions.RESTClientGetter
	streams          genericiooptions.IOStreams
}

func NewHelm(clusteradmFlags *genericclioptionsclusteradm.ClusteradmFlags, streams genericiooptions.IOStreams) *Helm {
	h := &Helm{
		settings: cli.New(),
		values: &values.Options{
			Values:     []string{},
			FileValues: []string{},
		},
		labels:           map[string]string{},
		clusteradmFlags:  clusteradmFlags,
		restClientGetter: clusteradmFlags.KubectlFactory,
		streams:          streams,
	}
	return h
}

func (h *Helm) restClientGetterOrDefault() genericclioptions.RESTClientGetter {
	if h.restClientGetter != nil {
		return h.restClientGetter
	}
	return h.settings.RESTClientGetter()
}

func (h *Helm) WithReleaseCmdLabel(cmd string) {
	h.labels[ReleaseLabel] = cmd
}

func (h *Helm) WithNamespace(ns string) {
	h.settings.SetNamespace(ns)
}

func (h *Helm) WithCreateNamespace(createNS bool) {
	h.createNamespace = createNS
}

func (h *Helm) AddFlags(fs *pflag.FlagSet) {
	fs.StringArrayVarP(&h.values.ValueFiles, "values", "f", []string{}, "specify values in a YAML file")
	fs.StringArrayVar(&h.values.Values, "set-string", []string{}, "set string for chart")
	fs.StringArrayVar(&h.values.Values, "set", []string{}, "set values for chart")
	fs.StringArrayVar(&h.values.FileValues, "set-file", []string{}, "set file for chart")
	fs.StringArrayVar(&h.values.JSONValues, "set-json", []string{}, "set json for chart")
	fs.StringArrayVar(&h.values.LiteralValues, "set-literal", []string{}, "set literal for chart")
	_ = fs.SetAnnotation("values", "HelmSet", []string{})
	_ = fs.SetAnnotation("set-string", "HelmSet", []string{})
	_ = fs.SetAnnotation("set", "HelmSet", []string{})
	_ = fs.SetAnnotation("set-file", "HelmSet", []string{})
	_ = fs.SetAnnotation("set-json", "HelmSet", []string{})
	_ = fs.SetAnnotation("set-literal", "HelmSet", []string{})
}

func (h *Helm) SetValue(key, value string) {
	h.values.Values = append(h.values.Values, fmt.Sprintf("%s=%s", key, value))
}

func (h *Helm) initActionConfig() (*action.Configuration, error) {
	cfg := new(action.Configuration)
	if err := cfg.Init(h.restClientGetterOrDefault(), h.settings.Namespace(), os.Getenv("HELM_DRIVER"), debug); err != nil {
		return nil, err
	}
	kc, ok := cfg.KubeClient.(*kube.Client)
	if !ok {
		return nil, fmt.Errorf("unexpected Helm kube client type %T", cfg.KubeClient)
	}
	kc.Namespace = h.settings.Namespace()
	return cfg, nil
}

// PrepareChart prepares the chart for installation
func (h *Helm) PrepareChart(ctx context.Context, repoName, repoURL string) error {
	// add repo
	repoFile := h.settings.RepositoryConfig

	// Ensure the file directory exists as it is required for file locking
	err := os.MkdirAll(filepath.Dir(repoFile), os.ModePerm)
	if err != nil && !os.IsExist(err) {
		log.Fatal(err)
	}

	// Acquire a file lock for process synchronization
	fileLock := flock.New(strings.Replace(repoFile, filepath.Ext(repoFile), ".lock", 1))
	lockCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	locked, err := fileLock.TryLockContext(lockCtx, time.Second)
	if err == nil && locked {
		defer func() {
			err := fileLock.Unlock()
			if err != nil {
				log.Fatal(err)
			}
		}()
	}
	if err != nil {
		log.Fatal(err)
	}

	b, err := os.ReadFile(repoFile)
	if err != nil && !os.IsNotExist(err) {
		log.Fatal(err)
	}

	var f repo.File
	if err := yaml.Unmarshal(b, &f); err != nil {
		log.Fatal(err)
	}

	// if repo not exist, add it
	if !f.Has(repoName) {
		c := repo.Entry{
			Name: repoName,
			URL:  repoURL,
		}

		r, err := repo.NewChartRepository(&c, getter.All(h.settings))
		if err != nil {
			log.Fatal(err)
		}

		if _, err := r.DownloadIndexFile(); err != nil {
			err := errors.Wrapf(err, "looks like %q is not a valid chart repository or cannot be reached", repoURL)
			log.Fatal(err)
		}

		f.Update(&c)

		if err := f.WriteFile(repoFile, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Fprintf(h.streams.Out, "%q has been added to your repositories\n", repoName)
	}

	// update repo
	var ocmRepo *repo.ChartRepository
	for _, cfg := range f.Repositories {
		if cfg.Name == repoName {
			r, err := repo.NewChartRepository(cfg, getter.All(h.settings))
			if err != nil {
				return err
			}
			ocmRepo = r
		}
	}
	fmt.Fprintln(h.streams.Out, "Hang tight while we grab the latest from ocm chart repository...")

	if _, err := ocmRepo.DownloadIndexFile(); err != nil {
		return fmt.Errorf("unable to get an update from the %q chart repository (%s):\n\t%s", ocmRepo.Config.Name, ocmRepo.Config.URL, err)
	}
	fmt.Fprintf(h.streams.Out, "Successfully got an update from the %q chart repository\n", ocmRepo.Config.Name)
	return nil
}

// InstallChart installs the chart
func (h *Helm) InstallChart(ctx context.Context, clusteradmCmd, chart, repo string) error {
	actionConfig, err := h.initActionConfig()
	if err != nil {
		return fmt.Errorf("failed to initialize Helm action configuration: %w", err)
	}
	client := action.NewInstall(actionConfig)
	client.CreateNamespace = h.createNamespace
	if h.clusteradmFlags.DryRun {
		client.DryRun = true
		client.ClientOnly = true
	}

	if client.Version == "" && client.Devel {
		client.Version = ">0.0.0-0"
	}
	client.ReleaseName = chart
	if client.Labels == nil {
		client.Labels = map[string]string{}
	}
	client.Labels[ReleaseLabel] = clusteradmCmd
	cp, err := client.LocateChart(fmt.Sprintf("%s/%s", repo, chart), h.settings)
	if err != nil {
		return fmt.Errorf("failed to locate Helm chart: %w", err)
	}

	debug("CHART PATH: %s\n", cp)

	p := getter.All(h.settings)
	vals, err := h.values.MergeValues(p)
	if err != nil {
		return fmt.Errorf("unable to merge Helm values: %w", err)
	}

	// Check chart dependencies to make sure all are present in /charts
	chartRequested, err := loader.Load(cp)
	if err != nil {
		return fmt.Errorf("unable to load Helm chart: %w", err)
	}

	validInstallableChart, err := isChartInstallable(chartRequested)
	if !validInstallableChart {
		return fmt.Errorf("unsupported Helm chart type: %w", err)
	}

	if req := chartRequested.Metadata.Dependencies; req != nil {
		// If CheckDependencies returns an error, we have unfulfilled dependencies.
		// As of Helm 2.4.0, this is treated as a stopping condition:
		// https://github.com/helm/helm/issues/2209
		if err := action.CheckDependencies(chartRequested, req); err != nil {
			if client.DependencyUpdate {
				man := &downloader.Manager{
					Out:              os.Stdout,
					ChartPath:        cp,
					Keyring:          client.Keyring,
					SkipUpdate:       false,
					Getters:          p,
					RepositoryConfig: h.settings.RepositoryConfig,
					RepositoryCache:  h.settings.RepositoryCache,
				}
				if err := man.Update(); err != nil {
					return fmt.Errorf("failed to update Helm chart dependencies: %w", err)
				}
			} else {
				return fmt.Errorf("failed to check Helm chart dependencies: %w", err)
			}
		}
	}

	client.Namespace = h.settings.Namespace()
	release, err := client.RunWithContext(ctx, chartRequested, vals)
	if err != nil {
		return fmt.Errorf("failed to install Helm chart: %w", err)
	}

	if h.clusteradmFlags.DryRun {
		fmt.Fprintln(h.streams.Out, release.Manifest)
	} else if len(release.Info.Notes) > 0 {
		fmt.Fprintln(h.streams.Out, release.Info.Notes)
	}

	return nil
}

// ReleaseStatus returns the status of the release's latest revision in the
// current namespace, or "" when the release has no history.
func (h *Helm) ReleaseStatus(name string) (release.Status, error) {
	actionConfig, err := h.initActionConfig()
	if err != nil {
		return "", fmt.Errorf("failed to initialize Helm action configuration: %w", err)
	}
	release, err := getLatestRelease(actionConfig, name)
	if err != nil {
		return "", err
	}
	if release == nil {
		return "", nil
	}
	return release.Info.Status, nil
}

func getLatestRelease(actionConfig *action.Configuration, name string) (*release.Release, error) {
	history, err := action.NewHistory(actionConfig).Run(name)
	if errors.Is(err, driver.ErrReleaseNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get history of release %s: %w", name, err)
	}
	releaseutil.Reverse(history, releaseutil.SortByRevision)
	// Helm skips revisions it cannot decode, so the history can be empty even though the name is taken.
	if len(history) == 0 || history[0].Info == nil {
		return nil, fmt.Errorf("release %s has no readable revision", name)
	}
	return history[0], nil
}

func isChartInstallable(ch *chart.Chart) (bool, error) {
	switch ch.Metadata.Type {
	case "", "application":
		return true, nil
	}
	return false, errors.Errorf("%s charts are not installable", ch.Metadata.Type)
}

func debug(format string, v ...interface{}) {
	format = fmt.Sprintf("[debug] %s\n", format)
	_ = log.Output(2, fmt.Sprintf(format, v...))
}

func (h *Helm) UninstallRelease(name string) error {
	actionConfig, err := h.initActionConfig()
	if err != nil {
		return fmt.Errorf("failed to initialize Helm action configuration: %w", err)
	}

	err = h.validateRelease(actionConfig, name)
	if err != nil {
		return fmt.Errorf("error uninstalling release %s: %w", name, err)
	}

	client := action.NewUninstall(actionConfig)
	if h.clusteradmFlags.DryRun {
		client.DryRun = true
	}
	_, err = client.Run(name)
	if err != nil {
		return err
	}

	return nil
}

func (h *Helm) validateRelease(actionConfig *action.Configuration, name string) error {
	history, err := getLatestRelease(actionConfig, name)
	if err != nil {
		return err
	}

	// If the release doesn't return history, let the uninstall handle the error.
	if history == nil {
		return nil
	}

	if history.Labels[ReleaseLabel] != h.labels[ReleaseLabel] {
		// TODO: Remove legacy check following v1.5
		switch name {
		case "governance-policy-framework", "argocd-agent-addon", "argocd-pull-integration":
			klog.Warningf("Helm release %s does not have the expected label %s=%s. "+
				"Assuming it was installed before the label was implemented.",
				name, ReleaseLabel, h.labels[ReleaseLabel])

			return nil
		}

		return fmt.Errorf(releaseLabelMissing, name, ReleaseLabel, h.labels[ReleaseLabel])
	}

	return nil
}
