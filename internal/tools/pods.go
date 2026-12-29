package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// getPods is like `kubectl get pods`: one line per pod.
func (c *cluster) getPods(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, any, error) {
	pods, err := c.k8s.CoreV1().Pods(c.ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("list pods: %w", err)
	}
	if len(pods.Items) == 0 {
		return text("no pods in namespace " + c.ns), nil, nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%-30s %-6s %-18s %-16s %s\n", "NAME", "READY", "STATUS", "RESTARTS", "AGE")
	for _, p := range pods.Items {
		ready, restarts := 0, 0
		var lastCrash time.Time
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Ready {
				ready++
			}
			restarts += int(cs.RestartCount)
			if t := cs.LastTerminationState.Terminated; t != nil && t.FinishedAt.After(lastCrash) {
				lastCrash = t.FinishedAt.Time
			}
		}
		readyCol := fmt.Sprintf("%d/%d", ready, len(p.Spec.Containers))
		restartCol := fmt.Sprint(restarts)
		if restarts > 0 {
			restartCol += " (" + ago(lastCrash) + ")" // like kubectl: "6 (2m ago)"
		}
		fmt.Fprintf(&b, "%-30s %-6s %-18s %-16s %s\n", p.Name, readyCol, podStatus(p), restartCol, ago(p.CreationTimestamp.Time))
	}
	return text(b.String()), nil, nil
}

// describePod is a short `kubectl describe pod`: only the lines that explain failures.
func (c *cluster) describePod(ctx context.Context, _ *mcp.CallToolRequest, in PodInput) (*mcp.CallToolResult, any, error) {
	p, err := c.k8s.CoreV1().Pods(c.ns).Get(ctx, in.Pod, metav1.GetOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("get pod %q: %w", in.Pod, err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Pod: %s\nStatus: %s\n", p.Name, podStatus(*p))

	for _, spec := range p.Spec.Containers {
		fmt.Fprintf(&b, "Container %s:\n  Image: %s\n", spec.Name, spec.Image)
		if mem, ok := spec.Resources.Limits[corev1.ResourceMemory]; ok {
			fmt.Fprintf(&b, "  Memory limit: %s\n", mem.String())
		}
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Name != spec.Name {
				continue
			}
			fmt.Fprintf(&b, "  State: %s\n  Restarts: %d\n", stateText(cs.State), cs.RestartCount)
			if t := cs.LastTerminationState.Terminated; t != nil {
				fmt.Fprintf(&b, "  Last crash: %s (exit code %d)\n", t.Reason, t.ExitCode)
			}
		}
	}

	// Pending pods explain themselves here, e.g. "0/1 nodes are available: Insufficient memory".
	for _, cond := range p.Status.Conditions {
		if cond.Status == corev1.ConditionFalse && cond.Message != "" {
			fmt.Fprintf(&b, "Problem: %s: %s\n", cond.Type, cond.Message)
		}
	}
	return text(b.String()), nil, nil
}

// podStatus returns the word kubectl shows: CrashLoopBackOff, ImagePullBackOff, OOMKilled, or the phase.
func podStatus(p corev1.Pod) string {
	for _, cs := range p.Status.ContainerStatuses {
		if w := cs.State.Waiting; w != nil && w.Reason != "" {
			return w.Reason
		}
		if t := cs.State.Terminated; t != nil && t.Reason != "" {
			return t.Reason
		}
	}
	return string(p.Status.Phase) // Running, Pending, Succeeded, Failed
}

// stateText turns a container state into one readable phrase.
func stateText(s corev1.ContainerState) string {
	switch {
	case s.Waiting != nil:
		return "Waiting (" + s.Waiting.Reason + ")"
	case s.Terminated != nil:
		return "Terminated (" + s.Terminated.Reason + ")"
	case s.Running != nil:
		return "Running"
	}
	return "Unknown"
}
