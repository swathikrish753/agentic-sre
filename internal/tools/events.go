package tools

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// getEvents is like `kubectl get events`, but only warnings and only the newest 10.
func (c *cluster) getEvents(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, any, error) {
	list, err := c.k8s.CoreV1().Events(c.ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("list events: %w", err)
	}

	// Keep warnings only. "Normal" events (Pulled, Started) are noise for a detective.
	var warnings []corev1.Event
	for _, e := range list.Items {
		if e.Type == corev1.EventTypeWarning {
			warnings = append(warnings, e)
		}
	}
	if len(warnings) == 0 {
		return text("no warning events in namespace " + c.ns), nil, nil
	}

	// Newest first, at most 10, so the model's notebook stays short.
	slices.SortFunc(warnings, func(a, b corev1.Event) int {
		return b.LastTimestamp.Compare(a.LastTimestamp.Time)
	})
	if len(warnings) > 10 {
		warnings = warnings[:10]
	}

	var b strings.Builder
	for _, e := range warnings {
		obj := strings.ToLower(e.InvolvedObject.Kind) + "/" + e.InvolvedObject.Name
		fmt.Fprintf(&b, "%s  %s  %s (x%d)\n", e.Reason, obj, e.Message, e.Count)
	}
	return text(b.String()), nil, nil
}
