// Package tools is the MCP server that exposes read-only Kubernetes tools to any MCP client.
package tools

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/client-go/kubernetes"
)

// cluster is what every tool needs: a Kubernetes client and the namespace to look in.
type cluster struct {
	k8s kubernetes.Interface // real client in main.go, a fake one in tests
	ns  string               // e.g. "shop"
}

// NoInput is for tools that need nothing from the model (get_pods, get_events).
type NoInput struct{}

// PodInput is for tools that look at one pod. The struct tags become the tool's JSON Schema.
type PodInput struct {
	Pod string `json:"pod" jsonschema:"exact pod name, as shown by get_pods"`
}

// NewServer builds an MCP server with the five read-only cluster tools.
func NewServer(k8s kubernetes.Interface, namespace string) *mcp.Server {
	c := &cluster{k8s: k8s, ns: namespace}
	s := mcp.NewServer(&mcp.Implementation{Name: "mcp-k8s", Version: "v0.3.0"}, nil)

	mcp.AddTool(s, &mcp.Tool{Name: "health_summary",
		Description: "Start here. Says HEALTHY or UNHEALTHY, then one line per pod; old restarts are marked as history."}, c.healthSummary)
	mcp.AddTool(s, &mcp.Tool{Name: "get_pods",
		Description: "List pods with their ready count, status, restarts (with when the last crash was) and age."}, c.getPods)
	mcp.AddTool(s, &mcp.Tool{Name: "describe_pod",
		Description: "Show one pod's image, memory limit, container state, last crash reason and scheduling problems."}, c.describePod)
	mcp.AddTool(s, &mcp.Tool{Name: "get_logs",
		Description: "Show the last 30 log lines of one pod (from the previous run if it crashed)."}, c.getLogs)
	mcp.AddTool(s, &mcp.Tool{Name: "get_events",
		Description: "Show recent warning events with how long ago each happened (crashes, failed pulls, scheduling)."}, c.getEvents)

	return s
}

// text wraps a string as a tool result the model can read.
func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}
