// Copyright Contributors to the Open Cluster Management project
package join

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/spiffe/go-spiffe/v2/spiffeid"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8swait "k8s.io/apimachinery/pkg/util/wait"

	operatorclient "open-cluster-management.io/api/client/operator/clientset/versioned"
	ocmfeature "open-cluster-management.io/api/feature"
	operatorv1 "open-cluster-management.io/api/operator/v1"
	"open-cluster-management.io/sdk-go/pkg/spiffe/idtemplate"

	"open-cluster-management.io/clusteradm/pkg/helpers"
	"open-cluster-management.io/clusteradm/pkg/helpers/printer"
	"open-cluster-management.io/clusteradm/pkg/helpers/wait"
)

// spiffeOptions are the join flags for the spiffe registration driver.
type spiffeOptions struct {
	hubGRPCEndpoint      string
	hubSPIFFEID          string
	trustDomain          string
	workloadAPISocket    string
	agentIDTemplate      string
	addOnAgentIDTemplate string
}

func (o *Options) isSPIFFE() bool { return o.registrationAuth == operatorv1.SPIFFEAuthType }

// checkSPIFFEFlags checks the join flags of a spiffe cluster. Agents use only their SVIDs, so a
// token or hub API server passed by mistake is refused rather than ignored.
func (o *Options) checkSPIFFEFlags(cmd *cobra.Command) error {
	// The spiffe driver supports only the Default and Singleton modes: in the hosted modes the
	// agents would need a stored credential for the managed cluster.
	if strings.EqualFold(o.mode, string(operatorv1.InstallModeHosted)) {
		return fmt.Errorf("--mode hosted is not supported with spiffe: use --mode default, " +
			"with --singleton for the Singleton mode")
	}
	if o.token != "" {
		return fmt.Errorf("--hub-token is not used with spiffe: agents authenticate with their SVIDs only")
	}
	if o.hubAPIServer != "" || o.caFile != "" || o.grpcServer != "" || o.grpcCAFile != "" {
		return fmt.Errorf("--hub-apiserver, --ca-file, --grpc-server and --grpc-ca-file are not used with spiffe; " +
			"use --hub-grpc-endpoint and --hub-spiffe-id")
	}
	if o.clusterName == "" {
		return fmt.Errorf("--cluster-name is required with spiffe")
	}
	if o.spiffe.hubGRPCEndpoint == "" {
		return fmt.Errorf("--hub-grpc-endpoint is required with spiffe")
	}
	if o.spiffe.hubSPIFFEID == "" {
		return fmt.Errorf("--hub-spiffe-id is required with spiffe")
	}
	if _, err := spiffeid.FromString(o.spiffe.hubSPIFFEID); err != nil {
		return fmt.Errorf("--hub-spiffe-id %q: %w", o.spiffe.hubSPIFFEID, err)
	}
	if o.spiffe.trustDomain != "" {
		if _, err := spiffeid.TrustDomainFromString(o.spiffe.trustDomain); err != nil {
			return fmt.Errorf("--spiffe-trust-domain %q: %w", o.spiffe.trustDomain, err)
		}
	}
	if t := o.spiffe.agentIDTemplate; t != "" {
		if _, err := idtemplate.Compile(idtemplate.KindAgent, t); err != nil {
			return fmt.Errorf("--spiffe-agent-id-template: %w", err)
		}
	}
	if t := o.spiffe.addOnAgentIDTemplate; t != "" {
		if _, err := idtemplate.Compile(idtemplate.KindAddOnAgent, t); err != nil {
			return fmt.Errorf("--spiffe-addon-agent-id-template: %w", err)
		}
	}
	if cmd != nil && cmd.Flags().Changed("addon-kubeclient-registration-auth") &&
		o.addonKubeClientRegistrationAuth != operatorv1.SPIFFEAuthType {
		return fmt.Errorf("with spiffe, add-on agents register with their own SVIDs; "+
			"--addon-kubeclient-registration-auth %s is not supported", o.addonKubeClientRegistrationAuth)
	}
	o.addonKubeClientRegistrationAuth = operatorv1.SPIFFEAuthType
	return nil
}

// checkSPIFFEBootstrap refuses MultipleHubs with spiffe, which a values file can set: it chooses
// among bootstrap kubeconfig Secrets, and a spiffe agent has none. It checks the merged values.
func (o *Options) checkSPIFFEBootstrap() error {
	// --mode hosted is refused with the flags; a values file can still set a hosted mode.
	if m := o.klusterletChartConfig.Klusterlet.Mode; m == operatorv1.InstallModeHosted || m == operatorv1.InstallModeSingletonHosted {
		return fmt.Errorf("the spiffe registration driver supports the Default and Singleton modes; the klusterlet values set mode %s", m)
	}
	rc := o.klusterletChartConfig.Klusterlet.RegistrationConfiguration
	if t := rc.BootstrapKubeConfigs.Type; t != "" && t != operatorv1.None {
		return fmt.Errorf("bootstrapKubeConfigs.type %s is not supported with spiffe: agents have no bootstrap kubeconfig", t)
	}
	for _, g := range rc.FeatureGates {
		if g.Feature == string(ocmfeature.MultipleHubs) && g.Mode == operatorv1.FeatureGateModeTypeEnable {
			return fmt.Errorf("the MultipleHubs feature gate is not supported with spiffe: it chooses among bootstrap kubeconfigs")
		}
	}
	return nil
}

// setSPIFFEDriver sets the Klusterlet's spiffe registration settings and feature gates.
func (o *Options) setSPIFFEDriver() {
	rc := &o.klusterletChartConfig.Klusterlet.RegistrationConfiguration
	rc.RegistrationDriver = operatorv1.RegistrationDriver{
		AuthType: operatorv1.SPIFFEAuthType,
		SPIFFE: &operatorv1.KlusterletSPIFFEConfig{
			HubEndpoint:          o.spiffe.hubGRPCEndpoint,
			HubSPIFFEID:          o.spiffe.hubSPIFFEID,
			TrustDomain:          o.spiffe.trustDomain,
			WorkloadAPISocket:    o.spiffe.workloadAPISocket,
			AgentIDTemplate:      o.spiffe.agentIDTemplate,
			AddOnAgentIDTemplate: o.spiffe.addOnAgentIDTemplate,
		},
	}
	rc.AddOnKubeClientRegistrationDriver = &operatorv1.AddOnRegistrationDriver{AuthType: operatorv1.SPIFFEAuthType}
	rc.FeatureGates = enableFeature(rc.FeatureGates, string(ocmfeature.SPIFFERegistration))
}

// enableSPIFFEWorkGate enables the work agent's SPIFFE feature gate.
func (o *Options) enableSPIFFEWorkGate() {
	wc := &o.klusterletChartConfig.Klusterlet.WorkConfiguration
	wc.FeatureGates = enableFeature(wc.FeatureGates, string(ocmfeature.SPIFFERegistration))
}

func enableFeature(gates []operatorv1.FeatureGate, feature string) []operatorv1.FeatureGate {
	for i := range gates {
		if gates[i].Feature == feature {
			gates[i].Mode = operatorv1.FeatureGateModeTypeEnable
			return gates
		}
	}
	return append(gates, operatorv1.FeatureGate{Feature: feature, Mode: operatorv1.FeatureGateModeTypeEnable})
}

// waitForSPIFFEAgentIDs waits until the Klusterlet is applied and reports its agents' SPIFFE IDs,
// and returns it. The platform can create the SPIRE entries for them before or after the join: an
// agent waits, not ready, until its SVID arrives. While the Klusterlet is refused, the reason is
// shown.
func waitForSPIFFEAgentIDs(ctx context.Context, w io.Writer, client operatorclient.Interface, timeout int64,
	name string) (*operatorv1.Klusterlet, error) {
	phase := &atomic.Value{}
	phase.Store("")
	spinner := printer.NewSpinnerWithStatus(w,
		"Waiting for the Klusterlet to report its agents' SPIFFE IDs...",
		500*time.Millisecond, "done.\n", phaseStatus(phase))
	spinner.Start()
	defer spinner.Stop()

	var klusterlet *operatorv1.Klusterlet
	err := k8swait.PollUntilContextTimeout(ctx, 3*time.Second, time.Duration(timeout)*time.Second, true,
		func(ctx context.Context) (bool, error) {
			k, err := client.OperatorV1().Klusterlets().Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return wait.HandlePollError(ctx, err, phase)
			}
			klusterlet = k
			c := meta.FindStatusCondition(k.Status.Conditions, operatorv1.ConditionKlusterletApplied)
			if c != nil && c.Status == metav1.ConditionFalse {
				phase.Store(c.Reason + ": " + c.Message)
			}
			// The apply in this run changed the spec: until the operator has reconciled it, the
			// status, agent IDs included, can be from an earlier spec, another cluster's even.
			current := k.Status.ObservedGeneration == k.Generation
			if !current {
				phase.Store(fmt.Sprintf("waiting for the operator to reconcile generation %d", k.Generation))
			}
			return current && c != nil && c.Status == metav1.ConditionTrue && k.Status.SPIFFE != nil &&
				len(k.Status.SPIFFE.AgentIDs) > 0, nil
		})
	return klusterlet, wait.TimeoutError(err, phase, "timed out waiting for klusterlet %s to report its agents' SPIFFE IDs", name)
}

// phaseStatus reports the last phase seen, for the spinner, which shows it only on a terminal.
func phaseStatus(phase *atomic.Value) func() string {
	return func() string { return phase.Load().(string) }
}

// printSPIFFENextSteps tells the admin which SPIFFE IDs to issue and how to accept the cluster.
func (o *Options) printSPIFFENextSteps(w io.Writer, klusterlet *operatorv1.Klusterlet) {
	cluster := o.klusterletChartConfig.Klusterlet.ClusterName
	if klusterlet == nil {
		fmt.Fprintf(w, "The Klusterlet %s is applied. Create SPIRE entries for its agents; their SPIFFE IDs are in "+
			"status.spiffe.agentIDs:\n\n"+
			"    kubectl get klusterlet %s -o jsonpath='{.status.spiffe.agentIDs}'\n\n",
			o.klusterletChartConfig.Klusterlet.Name, o.klusterletChartConfig.Klusterlet.Name)
	} else {
		fmt.Fprintf(w, "Create SPIRE entries for these SPIFFE IDs for %s:\n", cluster)
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		if klusterlet.Status.SPIFFE != nil {
			for _, id := range klusterlet.Status.SPIFFE.AgentIDs {
				fmt.Fprintf(tw, "  %s\t%s\n", id.Role, id.SPIFFEID)
			}
		}
		_ = tw.Flush()
		fmt.Fprintln(w)
		if c := meta.FindStatusCondition(klusterlet.Status.Conditions, operatorv1.ConditionSPIFFEAgentRolePolicyApplied); c != nil &&
			c.Status != metav1.ConditionTrue {
			fmt.Fprintf(w, "Note: the spiffe-role label check is not in place (%s): %s\n\n", c.Reason, c.Message)
		}
	}
	fmt.Fprintf(w, "The managed cluster's RBAC must keep everyone but cluster admins and OCM out of the agent namespace: "+
		"whoever can start a pod there with an agent's ServiceAccount gets its SVID.\n\n")
	fmt.Fprintf(w, "Then accept it on the hub:\n\n    %s accept --clusters %s\n\n", helpers.GetExampleHeader(), cluster)
}
