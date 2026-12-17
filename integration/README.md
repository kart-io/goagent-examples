# Integration Examples

Examples that combine several packages. Run from the repository root with `go run ./integration/<dir>`; none of them call a real LLM.

| Directory | Contents |
| --- | --- |
| `langchain-inspired` | `core` Runnable pipes, `core/observe`, `cache` and `codec/json` structured output parsing |
| `langchain-phase2` | `core/middleware` interceptor chains with logging and timing, plus host-implemented policy middleware (rate limit, auth, validation, circuit breaker) |
| `preconfig-agents` | Scenario agents (analysis, workflow, monitoring, research, RAG, chat) assembled as explicit `builder.Spec` values and `builder.Build`, with a mock LLM |

For human-in-the-loop pause and resume, see [human-in-the-loop](../human-in-the-loop/README.md) and [human-in-the-loop-interrupt](../human-in-the-loop-interrupt/README.md).

Business cases (DevOps, content review, auto-reply, refund approval with crash recovery, composable orchestration) live in [goagent-examples](https://github.com/kart-io/goagent-examples).
