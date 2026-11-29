// Copyright Contributors to the Open Cluster Management project
package join

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clienttesting "k8s.io/client-go/testing"

	fakeoperator "open-cluster-management.io/api/client/operator/clientset/versioned/fake"
	operatorv1 "open-cluster-management.io/api/operator/v1"
)

func TestSPIFFEJoinFlagErrors(t *testing.T) {
	cases := []struct {
		name   string
		modify func(o *Options)
		want   string
	}{
		{"bad trust domain", func(o *Options) { o.spiffe.trustDomain = "Not A Domain" }, "--spiffe-trust-domain"},
		{"bad add-on template", func(o *Options) {
			o.spiffe.addOnAgentIDTemplate = "spiffe://{trustDomain}/ocm/{cluster}/{addon}"
		}, "--spiffe-addon-agent-id-template"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, cmd, _ := spiffeJoinOptions(t)
			c.modify(o)
			if err := o.complete(cmd, nil); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want %q", err, c.want)
			}
		})
	}
}

// A feature gate already listed (for example disabled) is switched on, not added twice.
func TestEnableFeatureExisting(t *testing.T) {
	gates := enableFeature([]operatorv1.FeatureGate{{Feature: "SPIFFERegistration", Mode: operatorv1.FeatureGateModeTypeDisable}},
		"SPIFFERegistration")
	if len(gates) != 1 || gates[0].Mode != operatorv1.FeatureGateModeTypeEnable {
		t.Errorf("gates %+v", gates)
	}
}

func TestPhaseStatus(t *testing.T) {
	phase := &atomic.Value{}
	phase.Store("Recovering")
	if got := phaseStatus(phase)(); got != "Recovering" {
		t.Errorf("status %q", got)
	}
}

func klusterletWith(applied metav1.ConditionStatus, ids bool) *operatorv1.Klusterlet {
	k := &operatorv1.Klusterlet{ObjectMeta: metav1.ObjectMeta{Name: "klusterlet"}}
	meta.SetStatusCondition(&k.Status.Conditions, metav1.Condition{
		Type: operatorv1.ConditionKlusterletApplied, Status: applied, Reason: "R", Message: "m"})
	if ids {
		k.Status.SPIFFE = &operatorv1.KlusterletSPIFFEStatus{AgentIDs: []operatorv1.SPIFFEAgentID{
			{Role: "work", SPIFFEID: "spiffe://ocm-hub.example.org/ocm/cluster/cluster1/agent/work"}}}
	}
	return k
}

// join --wait returns once the Klusterlet is applied and reports its agents' SPIFFE IDs.
func TestWaitForSPIFFEAgentIDs(t *testing.T) {
	client := fakeoperator.NewSimpleClientset(klusterletWith(metav1.ConditionTrue, false))
	gets := 0
	client.PrependReactor("get", "klusterlets", func(clienttesting.Action) (bool, runtime.Object, error) {
		gets++
		return true, klusterletWith(metav1.ConditionTrue, gets > 1), nil
	})
	got, err := waitForSPIFFEAgentIDs(context.Background(), &bytes.Buffer{}, client, 10, "klusterlet")
	if err != nil || got == nil || gets < 2 {
		t.Fatalf("klusterlet %v, err %v after %d reads", got, err, gets)
	}

	// Status from an earlier spec (another cluster's agent IDs, say) is not taken: it waits for
	// the operator to reconcile the generation just applied.
	stale := klusterletWith(metav1.ConditionTrue, true)
	stale.Generation, stale.Status.ObservedGeneration = 2, 1
	staleClient := fakeoperator.NewSimpleClientset(stale)
	staleGets := 0
	staleClient.PrependReactor("get", "klusterlets", func(clienttesting.Action) (bool, runtime.Object, error) {
		staleGets++
		k := stale.DeepCopy()
		if staleGets > 1 {
			k.Status.ObservedGeneration = 2
		}
		return true, k, nil
	})
	if got, err := waitForSPIFFEAgentIDs(context.Background(), &bytes.Buffer{}, staleClient, 10, "klusterlet"); err != nil ||
		got == nil || got.Status.ObservedGeneration != 2 || staleGets < 2 {
		t.Fatalf("klusterlet %v, err %v after %d reads: took a status from an earlier spec", got, err, staleGets)
	}

	// Refused: a timeout that gives the reason.
	refused := fakeoperator.NewSimpleClientset(klusterletWith(metav1.ConditionFalse, true))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := waitForSPIFFEAgentIDs(ctx, &bytes.Buffer{}, refused, 1, "klusterlet"); err == nil {
		t.Error("no error although the Klusterlet was never applied")
	}

	// A failed read is retried.
	flaky := fakeoperator.NewSimpleClientset(klusterletWith(metav1.ConditionTrue, true))
	failed := false
	flaky.PrependReactor("get", "klusterlets", func(clienttesting.Action) (bool, runtime.Object, error) {
		if !failed {
			failed = true
			return true, nil, errors.New("connection refused")
		}
		return false, nil, nil
	})
	if got, err := waitForSPIFFEAgentIDs(context.Background(), &bytes.Buffer{}, flaky, 10, "klusterlet"); err != nil || got == nil {
		t.Errorf("klusterlet %v, err %v", got, err)
	}
}

// The next steps say when the spiffe-role label check isn't in place, and why.
func TestSPIFFENextStepsPolicyNotInPlace(t *testing.T) {
	o, _, _ := spiffeJoinOptions(t)
	k := klusterletWith(metav1.ConditionTrue, true)
	meta.SetStatusCondition(&k.Status.Conditions, metav1.Condition{Type: operatorv1.ConditionSPIFFEAgentRolePolicyApplied,
		Status: metav1.ConditionFalse, Reason: operatorv1.ReasonSPIFFEAgentRolePolicyNotServed, Message: "not served"})
	out := &bytes.Buffer{}
	o.printSPIFFENextSteps(out, k)
	if !strings.Contains(out.String(), "NotServed") {
		t.Errorf("output:\n%s", out)
	}
}

// MultipleHubs, from a values file, is refused with spiffe before anything is applied.
func TestSPIFFEJoinRefusesMultipleHubs(t *testing.T) {
	for _, c := range []struct {
		name   string
		modify func(rc *operatorv1.RegistrationConfiguration)
	}{
		{"bootstrap kubeconfigs from local Secrets", func(rc *operatorv1.RegistrationConfiguration) {
			rc.BootstrapKubeConfigs.Type = operatorv1.LocalSecrets
		}},
		{"the MultipleHubs feature gate", func(rc *operatorv1.RegistrationConfiguration) {
			rc.FeatureGates = append(rc.FeatureGates, operatorv1.FeatureGate{Feature: "MultipleHubs",
				Mode: operatorv1.FeatureGateModeTypeEnable})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			o, cmd, _ := spiffeJoinOptions(t)
			if err := o.complete(cmd, nil); err != nil {
				t.Fatal(err)
			}
			c.modify(&o.klusterletChartConfig.Klusterlet.RegistrationConfiguration)
			if err := o.validate(context.TODO()); err == nil || !strings.Contains(err.Error(), "not supported with spiffe") {
				t.Errorf("validate: %v", err)
			}
		})
	}
}

// A hosted mode from a values file is refused with spiffe before anything is applied; --mode
// hosted is refused with the flags.
func TestSPIFFEJoinRefusesHostedModeFromValues(t *testing.T) {
	for _, mode := range []operatorv1.InstallMode{operatorv1.InstallModeHosted, operatorv1.InstallModeSingletonHosted} {
		t.Run(string(mode), func(t *testing.T) {
			o, cmd, _ := spiffeJoinOptions(t)
			if err := o.complete(cmd, nil); err != nil {
				t.Fatal(err)
			}
			o.klusterletChartConfig.Klusterlet.Mode = mode
			if err := o.validate(context.TODO()); err == nil || !strings.Contains(err.Error(), "Default and Singleton") {
				t.Errorf("validate: %v", err)
			}
		})
	}
}
