package kubernetes

import (
	"context"
	"testing"

	"github.com/chaosblade-io/chaosblade-spec-go/spec"
	"github.com/chaosblade-io/chaosblade/apis/chaosblade/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type statusClient struct {
	client.Client
	status v1alpha1.ChaosBladeStatus
}

func (c *statusClient) Get(_ context.Context, _ client.ObjectKey, object client.Object, _ ...client.GetOption) error {
	object.(*v1alpha1.ChaosBlade).Status = c.status
	return nil
}

func TestQueryStatusWaitsForReservedChild(t *testing.T) {
	const (
		uid      = "parent"
		child    = "reserved-child"
		failCode = 63000
	)
	previousClient := cli
	fake := &statusClient{}
	cli = fake
	t.Cleanup(func() { cli = previousClient })
	ctx := context.WithValue(context.Background(), spec.Uid, uid)

	for _, tt := range []struct {
		name      string
		operation string
		phase     v1alpha1.ClusterPhase
		resource  v1alpha1.ResourceStatus
		code      int32
		done      bool
	}{
		{"initial", QueryCreate, v1alpha1.ClusterPhaseInitial, v1alpha1.ResourceStatus{}, spec.UnexpectedStatus.Code, false},
		{"reserved", QueryCreate, v1alpha1.ClusterPhaseInitialized, v1alpha1.ResourceStatus{}, spec.UnexpectedStatus.Code, false},
		{"updating with interim code", QueryCreate, v1alpha1.ClusterPhaseUpdating, v1alpha1.ResourceStatus{Code: failCode}, failCode, false},
		{"running", QueryCreate, v1alpha1.ClusterPhaseRunning, v1alpha1.ResourceStatus{State: v1alpha1.SuccessState, Success: true}, 200, true},
		{"creation error", QueryCreate, v1alpha1.ClusterPhaseError, v1alpha1.ResourceStatus{State: v1alpha1.ErrorState, Code: failCode, Error: "injection failed"}, failCode, true},
		{"destroy still pending", QueryDestroy, v1alpha1.ClusterPhaseRunning, v1alpha1.ResourceStatus{State: v1alpha1.SuccessState, Success: true}, spec.UnexpectedStatus.Code, false},
		{"destroyed", QueryDestroy, v1alpha1.ClusterPhaseDestroyed, v1alpha1.ResourceStatus{State: v1alpha1.DestroyedState, Success: true}, 200, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resource := tt.resource
			resource.Id = child
			fake.status = v1alpha1.ChaosBladeStatus{
				Phase: tt.phase,
				ExpStatuses: []v1alpha1.ExperimentStatus{{
					State:       "NetworkTargetsReserved",
					ResStatuses: []v1alpha1.ResourceStatus{resource},
				}},
			}
			response, done := QueryStatus(ctx, tt.operation, "", "", "")
			if done != tt.done || response.Code != tt.code || response.Success != (tt.code == 200) {
				t.Fatalf("got code=%d, success=%t, done=%t; want code=%d, done=%t", response.Code, response.Success, done, tt.code, tt.done)
			}
			result, ok := response.Result.(StatusResult)
			if !ok || result.Uid != uid || len(result.Statuses) != 1 || result.Statuses[0].Id != child {
				t.Fatalf("expected original parent and child status, got %#v", response.Result)
			}
		})
	}
}
