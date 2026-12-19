// mcp-k8s is a standalone MCP server exposing read-only cluster tools over stdio.
// Any MCP client can launch it: our copilot, Claude Desktop, an IDE.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/swathikrish753/agentic-sre/internal/tools"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func main() {
	k8s, err := connect()
	if err != nil {
		fail(err)
	}
	ns := os.Getenv("K8S_NAMESPACE")
	if ns == "" {
		ns = "shop" // the Day 5 namespace
	}
	// stdout carries the MCP protocol, so errors must go to stderr.
	if err := tools.NewServer(k8s, ns).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fail(err)
	}
}

// connect uses the same file kubectl uses (~/.kube/config, or $KUBECONFIG).
// With no file, it falls back to the pod's ServiceAccount (when running inside the cluster).
func connect() (kubernetes.Interface, error) {
	path := os.Getenv("KUBECONFIG")
	if path == "" {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, ".kube", "config")
		}
	}
	if _, err := os.Stat(path); err != nil {
		path = "" // no kubeconfig: try in-cluster
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", path)
	if err != nil {
		return nil, fmt.Errorf("kubernetes config: %w", err)
	}
	return kubernetes.NewForConfig(cfg)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mcp-k8s:", err)
	os.Exit(1)
}
