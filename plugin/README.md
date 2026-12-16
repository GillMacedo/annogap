# annogap plugin

This plugin adds the `checking-ignored-annotations` skill to Claude Code. When you ask why Prometheus doesn't scrape some Pods, why a Helm hook Job runs as an ordinary resource or breaks the next upgrade with `spec.template: field is immutable`, why the cluster autoscaler or Karpenter evicts Pods marked as safe, why an ingress-nginx setting has no effect, or ask for a review of Kubernetes manifests or a Helm chart, Claude runs the bundled `scripts/run.sh`, which builds annogap from the Go files next to it. annogap reads rendered manifests, never a cluster, and reports annotations that nothing reads where they are. It needs Go 1.22 or newer. See the repository README for examples and limits.

Install it with:

    claude plugin marketplace add GillMacedo/annogap
    claude plugin install annogap@annogap-marketplace
