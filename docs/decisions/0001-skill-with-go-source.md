# 0001: A skill with Go source, not an MCP server

**Decision:** ship annogap as a Claude Code skill whose script builds a standard-library Go program from source, and as a plain CLI.

**Why:** the check reads files and prints a report. Claude can run it with Bash, so an MCP server would add a process and a protocol without giving the agent anything it can't already do. Go matches the repo family and runs the same on Linux, macOS and CI. Building from source means no binaries to publish or trust.

**Alternatives:** an MCP server (no added capability), Python (one more runtime for Go and Kubernetes users), a kube-linter custom check (its templates can't compare the pod template with the workload's metadata).
