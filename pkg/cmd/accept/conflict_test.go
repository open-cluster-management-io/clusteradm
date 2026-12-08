// Copyright Contributors to the Open Cluster Management project
package accept

import (
	"errors"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"
)

// A CSR approval that conflicted is found inside the aggregate, so accept retries it.
func TestFirstConflict(t *testing.T) {
	conflict := apierrors.NewConflict(schema.GroupResource{Resource: "certificatesigningrequests"}, "csr1", errors.New("changed"))
	other := errors.New("forbidden")
	if got := firstConflict(utilerrors.NewAggregate([]error{other, conflict})); !apierrors.IsConflict(got) {
		t.Errorf("aggregate: got %v, want the conflict", got)
	}
	if got := firstConflict(utilerrors.NewAggregate([]error{other})); got != nil {
		t.Errorf("aggregate without a conflict: got %v", got)
	}
	if got := firstConflict(conflict); !apierrors.IsConflict(got) {
		t.Errorf("plain conflict: got %v", got)
	}
	if got := firstConflict(other); got != nil {
		t.Errorf("plain error: got %v", got)
	}
}
