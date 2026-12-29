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

// recent is how far back a crash still counts as "happening now".
// Older crashes (e.g. cart restarting while redis was still starting up) are history.
const recent = 10 * time.Minute

// healthSummary gives the model a verdict first: HEALTHY or UNHEALTHY, then one line per pod.
func (c *cluster) healthSummary(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, any, error) {
	pods, err := c.k8s.CoreV1().Pods(c.ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("list pods: %w", err)
	}
	if len(pods.Items) == 0 {
		return text("no pods in namespace " + c.ns), nil, nil
	}

	var lines []string
	problems := 0
	for _, p := range pods.Items {
		ok, why := podHealth(p)
		label := "OK     "
		if !ok {
			label = "PROBLEM"
			problems++
		}
		lines = append(lines, fmt.Sprintf("%s  %s  %s", label, p.Name, why))
	}

	verdict := fmt.Sprintf("HEALTHY: all %d pods are running and ready.", len(pods.Items))
	if problems > 0 {
		verdict = fmt.Sprintf("UNHEALTHY: %d of %d pods have problems.", problems, len(pods.Items))
	}
	return text(verdict + "\n" + strings.Join(lines, "\n")), nil, nil
}

// podHealth decides if one pod is fine, and says why in a few words.
func podHealth(p corev1.Pod) (bool, string) {
	status := podStatus(p)
	if p.Status.Phase == corev1.PodPending {
		for _, cond := range p.Status.Conditions {
			if cond.Status == corev1.ConditionFalse && cond.Message != "" {
				return false, "Pending: " + cond.Message
			}
		}
	}

	ready, restarts, lastCrash := 0, 0, time.Time{}
	for _, cs := range p.Status.ContainerStatuses {
		if cs.Ready {
			ready++
		}
		restarts += int(cs.RestartCount)
		if t := cs.LastTerminationState.Terminated; t != nil && t.FinishedAt.After(lastCrash) {
			lastCrash = t.FinishedAt.Time
		}
	}
	why := fmt.Sprintf("%s, ready %d/%d", status, ready, len(p.Spec.Containers))
	if restarts > 0 {
		why += fmt.Sprintf(", %d restarts, last crash %s", restarts, ago(lastCrash))
	}

	allReady := status == string(corev1.PodRunning) && ready == len(p.Spec.Containers)
	crashedRecently := !lastCrash.IsZero() && time.Since(lastCrash) < recent
	if allReady && crashedRecently {
		return false, why + " (still crashing)"
	}
	if allReady && restarts > 0 {
		return true, why + " (old restarts, now stable)"
	}
	return allReady, why
}
