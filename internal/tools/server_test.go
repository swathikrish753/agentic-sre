package tools

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

// A tiny pretend cluster: cart is crash-looping, catalog is fine, mongo can't be scheduled.
func demoCluster() []runtime.Object {
	now := time.Now()
	pod := func(name string, phase corev1.PodPhase, st corev1.ContainerStatus) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "shop",
				CreationTimestamp: metav1.NewTime(now.Add(-time.Hour))},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{
				Name: st.Name, Image: "ecom/" + st.Name + ":dev",
				Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{
					corev1.ResourceMemory: resource.MustParse("128Mi")}},
			}}},
			Status: corev1.PodStatus{Phase: phase, ContainerStatuses: []corev1.ContainerStatus{st}},
		}
	}
	cart := pod("cart-6f8c9d7b5-k2x4p", corev1.PodRunning, corev1.ContainerStatus{
		Name: "cart", RestartCount: 6,
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
		LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			Reason: "Error", ExitCode: 1, FinishedAt: metav1.NewTime(now.Add(-2 * time.Minute))}},
	})
	catalog := pod("catalog-7d4b8c6f9-m9q2r", corev1.PodRunning, corev1.ContainerStatus{
		Name: "catalog", Ready: true,
		State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
	})
	mongo := pod("mongo-5f6d8b7c4-p8w3z", corev1.PodPending, corev1.ContainerStatus{Name: "mongo"})
	mongo.Status.ContainerStatuses = nil // never started
	mongo.Status.Conditions = []corev1.PodCondition{{
		Type: corev1.PodScheduled, Status: corev1.ConditionFalse,
		Message: "0/1 nodes are available: 1 Insufficient memory.",
	}}

	event := func(name, typ, reason, msg string, count int32, at time.Time) *corev1.Event {
		return &corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: name, Namespace: "shop"},
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "cart-6f8c9d7b5-k2x4p"},
			Type:           typ, Reason: reason, Message: msg, Count: count,
			LastTimestamp: metav1.NewTime(at),
		}
	}
	return []runtime.Object{cart, catalog, mongo,
		event("e1", "Normal", "Pulled", "Container image already present", 1, now.Add(-time.Minute)),
		event("e2", "Warning", "BackOff", "Back-off restarting failed container cart", 12, now.Add(-2*time.Minute)),
	}
}

// call starts the server on a fake cluster and calls one tool through a real MCP client.
func call(t *testing.T, tool string, args map[string]any) (string, bool) {
	t.Helper()
	return callOn(t, demoCluster(), tool, args)
}

// callOn is call, but on any pretend cluster you pass in.
func callOn(t *testing.T, objs []runtime.Object, tool string, args map[string]any) (string, bool) {
	t.Helper()
	ctx := context.Background()
	clientT, serverT := mcp.NewInMemoryTransports()
	if _, err := NewServer(fake.NewClientset(objs...), "shop").Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestTools(t *testing.T) {
	tests := []struct {
		name, tool string
		args       map[string]any
		want       []string // every string must appear in the output
		wantErr    bool
	}{
		{name: "get_pods shows crash and pending", tool: "get_pods",
			want: []string{"cart-6f8c9d7b5-k2x4p", "0/1", "CrashLoopBackOff", "6 (2m ago)", "catalog-7d4b8c6f9-m9q2r", "1/1", "Running", "Pending", "AGE", "1h ago"}},
		{name: "describe crashing pod", tool: "describe_pod", args: map[string]any{"pod": "cart-6f8c9d7b5-k2x4p"},
			want: []string{"Image: ecom/cart:dev", "Memory limit: 128Mi", "Waiting (CrashLoopBackOff)", "Last crash: Error (exit code 1)"}},
		{name: "describe pending pod", tool: "describe_pod", args: map[string]any{"pod": "mongo-5f6d8b7c4-p8w3z"},
			want: []string{"Status: Pending", "Problem: PodScheduled: 0/1 nodes are available: 1 Insufficient memory."}},
		{name: "describe unknown pod", tool: "describe_pod", args: map[string]any{"pod": "nope"},
			want: []string{`"nope"`, "not found"}, wantErr: true},
		{name: "get_logs", tool: "get_logs", args: map[string]any{"pod": "cart-6f8c9d7b5-k2x4p"},
			want: []string{"fake logs"}}, // the fake client always answers "fake logs"
		{name: "get_events keeps warnings only", tool: "get_events",
			want: []string{"2m ago  BackOff  pod/cart-6f8c9d7b5-k2x4p  Back-off restarting failed container cart (x12)"}},
		{name: "health_summary finds both problems", tool: "health_summary",
			want: []string{"UNHEALTHY: 2 of 3 pods have problems.",
				"PROBLEM  cart-6f8c9d7b5-k2x4p  CrashLoopBackOff, ready 0/1, 6 restarts, last crash 2m ago",
				"OK       catalog-7d4b8c6f9-m9q2r  Running, ready 1/1",
				"PROBLEM  mongo-5f6d8b7c4-p8w3z  Pending: 0/1 nodes are available: 1 Insufficient memory."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, isErr := call(t, tt.tool, tt.args)
			if isErr != tt.wantErr {
				t.Fatalf("isError = %v, output:\n%s", isErr, got)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("output is missing %q:\n%s", w, got)
				}
			}
		})
	}

	if got, _ := call(t, "get_events", nil); strings.Contains(got, "Pulled") {
		t.Errorf("Normal events should be hidden:\n%s", got)
	}
}

// The bug from the first real run: a healthy shop whose cart crashed 3 times at startup, 3 hours ago.
// That is history, so the verdict must be HEALTHY.
func TestHealthSummaryOldRestartsAreHistory(t *testing.T) {
	cart := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "cart-1", Namespace: "shop"},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "cart"}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
			Name: "cart", Ready: true, RestartCount: 3,
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				Reason: "Error", FinishedAt: metav1.NewTime(time.Now().Add(-3 * time.Hour))}},
		}}},
	}
	got, _ := callOn(t, []runtime.Object{cart}, "health_summary", nil)
	for _, w := range []string{"HEALTHY: all 1 pods are running and ready.", "last crash 3h ago (old restarts, now stable)"} {
		if !strings.Contains(got, w) {
			t.Errorf("output is missing %q:\n%s", w, got)
		}
	}
}
