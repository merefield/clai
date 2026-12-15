package runner

import "context"

// Agent commands may invoke CLAI indirectly via a script or a shell alias.
// Propagate the guard to child processes without changing the parent shell.
const AgentChildEnv = "CLAI_AGENT_CHILD"
const NestedAgentError = "nested CLAI requests are disabled inside an agent command"

type agentCommandKey struct{}

func WithAgentGuard(ctx context.Context) context.Context {
	return context.WithValue(ctx, agentCommandKey{}, true)
}
