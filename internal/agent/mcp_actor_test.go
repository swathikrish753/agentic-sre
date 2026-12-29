package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/swathikrish753/agentic-sre/internal/tools"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// crashingCart is one pod in a fake cluster: cart, stuck in CrashLoopBackOff.
var crashingCart = &corev1.Pod{
	ObjectMeta: metav1.ObjectMeta{Name: "cart-6f8c9d7b5-k2x4p", Namespace: "shop"},
	Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "cart", Image: "ecom/cart:dev"}}},
	Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
		Name: "cart", RestartCount: 6,
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
	}}},
}

// newTestMCPActor connects a real MCP client to the real tools server (on a fake cluster) through in-memory pipes.
func newTestMCPActor(t *testing.T) *MCPActor {
	t.Helper()
	ctx := context.Background()

	clientT, serverT := mcp.NewInMemoryTransports()
	if _, err := tools.NewServer(fake.NewClientset(crashingCart), "shop").Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "copilot-test", Version: "v0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })

	a, err := NewMCPActor(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestMCPActorAct(t *testing.T) {
	a := newTestMCPActor(t)
	ctx := context.Background()

	if got := strings.Join(a.ToolNames(), ","); got != "describe_pod,get_events,get_logs,get_pods,health_summary" {
		t.Fatalf("ToolNames = %s", got)
	}

	tests := []struct {
		name, tool, input string
		want, wantErr     string
	}{
		{name: "plain input", tool: "describe_pod", input: "cart-6f8c9d7b5-k2x4p", want: "CrashLoopBackOff"},
		{name: "json input", tool: "describe_pod", input: `{"pod":"cart-6f8c9d7b5-k2x4p"}`, want: "Restarts: 6"},
		{name: "no-input tool ignores stray input", tool: "get_pods", input: "shop", want: "CrashLoopBackOff"},
		{name: "tool error reaches the model", tool: "describe_pod", input: "nope", wantErr: `"nope" not found`},
		{name: "missing required arg", tool: "get_logs", input: "", wantErr: "pod"},
		{name: "unknown tool", tool: "delete_cluster", input: "now", wantErr: `unknown tool "delete_cluster"`},
		{name: "bad json", tool: "get_logs", input: "{pod:", wantErr: "not valid JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := a.Act(ctx, tt.tool, tt.input)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !strings.Contains(got, tt.want) {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

// The same Day 2 loop, unchanged, now driving real MCP tools.
func TestRunWithMCPActor(t *testing.T) {
	brain := &scriptedLLM{replies: []string{
		"Thought: check pods\nAction: get_pods\nAction Input: none",
		"Thought: cart is crashing\nAction: describe_pod\nAction Input: cart-6f8c9d7b5-k2x4p",
		"Final Answer: cart is in CrashLoopBackOff after 6 restarts",
	}}
	a := New(brain, newTestMCPActor(t), "test", 6, quietLogger())

	if _, err := a.Run(context.Background(), "Why is cart down?"); err != nil {
		t.Fatal(err)
	}
	lastObs := brain.last[len(brain.last)-1].Content
	if !strings.Contains(lastObs, "Observation: Pod: cart-6f8c9d7b5-k2x4p") {
		t.Fatalf("last observation = %q", lastObs)
	}
}
