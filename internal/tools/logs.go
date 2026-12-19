package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
)

// getLogs is like `kubectl logs --tail=30`, with one twist for crashing pods.
func (c *cluster) getLogs(ctx context.Context, _ *mcp.CallToolRequest, in PodInput) (*mcp.CallToolResult, any, error) {
	logs, err := c.readLogs(ctx, in.Pod, false)

	// A crashing pod's new run is often empty or not started yet.
	// The reason it died is in the previous run, like `kubectl logs --previous`.
	if err != nil || strings.TrimSpace(logs) == "" {
		if prev, perr := c.readLogs(ctx, in.Pod, true); perr == nil && strings.TrimSpace(prev) != "" {
			return text("(previous run)\n" + prev), nil, nil
		}
	}
	if err != nil {
		return nil, nil, fmt.Errorf("logs of pod %q: %w", in.Pod, err)
	}
	if strings.TrimSpace(logs) == "" {
		return text("(no logs yet)"), nil, nil
	}
	return text(logs), nil, nil
}

// readLogs fetches the last 30 lines of the current (or previous) run.
func (c *cluster) readLogs(ctx context.Context, pod string, previous bool) (string, error) {
	tail := int64(30)
	opts := &corev1.PodLogOptions{TailLines: &tail, Previous: previous}
	raw, err := c.k8s.CoreV1().Pods(c.ns).GetLogs(pod, opts).DoRaw(ctx)
	return string(raw), err
}
