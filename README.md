# agentic-sre

An autonomous SRE agent written in Go. It watches a Kubernetes cluster, diagnoses
failures (CrashLoopBackOff, ImagePullBackOff, OOMKilled, Pending), and proposes fixes
that a human approves before they run. Every run is traced, and an eval harness
measures how well it performs.

> Status: in progress. Days 1-4 of 22 are done (LLM client, ReAct loop, MCP tools, tracing).

## How it works

```
cmd/copilot ──▶ Agent.Run (ReAct loop) ──▶ llm.Client ──▶ Ollama (local) / cloud model
                     │
                     ├──▶ MCPActor ──stdio──▶ mcp-k8s (MCP server) ──▶ Kubernetes
                     └──▶ history []Message (the agent's working memory)
```

Each step the model replies in a fixed format:

```
Thought: the cart pod is crashing, check its logs
Action: get_logs
Action Input: cart-7d9f8b6c5-x2k4p
```

The loop runs the tool, sends the result back as `Observation: ...`, and repeats until
the model replies with `Final Answer: ...`.

Two interfaces carry the design, so the loop never changes when either side is swapped:

- **`llm.Client`**: Ollama, a cloud model, or a scripted fake in tests.
- **`Actor`**: real MCP tools via `MCPActor`, or canned `FakeActor` in loop tests.

### Every run is traced

Each run writes `traces/<run-id>.jsonl`: one line per step (action, observation, tokens in
and out, time, ₹ cost), then one summary line (outcome, steps,
total tokens, total time, total cost). Token counts come straight from Ollama's response.
A local model costs ₹0; cloud prices are added per model when one is plugged in.
The summary line looks like this (values from a scripted test run, not a real model):

```json
{"run_id":"20261125-142438","model":"llama3.2:3b","outcome":"final_answer","steps":3,"tokens_in":810,"tokens_out":75,"ms":3,"cost_inr":0}
```

### Safety built into the loop

- Four exits: final answer, max steps, context timeout, LLM error.
- Model output is not trusted: invented `Observation:` lines are cut, a reply in the
  wrong format gets a reminder instead of a crash, and tool errors become observations
  so the model can recover.

## Layout

```
cmd/copilot/        entrypoint: starts mcp-k8s, wires brain + hands + agent, runs one task
cmd/mcp-k8s/        standalone MCP server over stdio (works with any MCP client)
internal/tools/     read-only cluster tools over client-go: health_summary, get_pods, describe_pod, get_logs, get_events
internal/llm/       Client interface + OllamaClient (net/http, streaming via NDJSON)
internal/agent/     ReAct loop, prompt, reply parser, Actor interface, MCPActor
internal/trace/     JSONL run traces + ₹ cost model per model
pkg/config/         env-driven config with defaults
pkg/logger/         logrus setup (text or JSON)
deploy/ecommerce/   Day 5 test cluster: Dockerfile + YAML for cart, catalog, redis, mongo
docs/adr/           architecture decisions
```

## Run it

Requires Go 1.25+ and [Ollama](https://ollama.com).

```sh
ollama pull llama3.2:3b
make build
./bin/copilot "The cart service is down. Find out why."
```

The copilot starts `bin/mcp-k8s` as a child process and talks MCP to it over
stdin/stdout. `mcp-k8s` also works on its own with any MCP client.

`mcp-k8s` reads the cluster with the same kubeconfig as kubectl (`$KUBECONFIG` or
`~/.kube/config`; in-cluster ServiceAccount if neither exists) and looks in
namespace `K8S_NAMESPACE` (default `shop`). All five tools are read-only.

Config comes from env vars: `LLM_BASE_URL` (default `http://localhost:11434`),
`LLM_MODEL` (default `llama3.2:3b`), `MCP_K8S_SERVER` (default `bin/mcp-k8s`),
`TRACE_DIR` (default `traces`), `LOG_LEVEL`, `LOG_FORMAT`.

## The test cluster (Day 5)

The agent needs something to watch: a slim copy of the
[ecommerce](https://github.com/swathikrish753/ecommerce) app on minikube.

```
cart (8082) ──gRPC──▶ catalog (8081/9081) ──▶ mongo
   └──────────────▶ redis
```

With the ecommerce repo cloned next to this one (`../ecommerce`):

```sh
make cluster-up     # minikube start, build images inside minikube, apply YAML, wait
kubectl -n shop get pods
make cluster-down   # delete the shop namespace
```

## Test

```sh
make test   # go test -race ./...
```

Tests need no Ollama: the LLM is replaced by a scripted fake, the Ollama client is
tested against an `httptest` server, and the MCP server is tested both in memory and
as a real child process over stdio.

## Roadmap

| Phase | Days | What |
|---|---|---|
| 0. Foundations | 1-4 | ✅ LLM client · ✅ ReAct loop · ✅ MCP tools · ✅ tracing & token accounting |
| 1. Environment | 5-6 | ✅ minikube + slim ecommerce app · ✅ read-only cluster tools |
| 2. Diagnosis | 7-12 | failure classes · structured report · eval harness (20 injected failures) |
| 3. Remediation | 13-18 | write tools · guardrails (dry-run, approval, allowlist) · remediation evals |
| 4. Polish | 19-22 | memory · planning · local vs cloud model head-to-head · demo |
