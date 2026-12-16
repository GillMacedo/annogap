# Changelog

All notable changes are documented here, in [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format. This project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-16

### Added
- `ON-WORKLOAD`: pod annotations (prometheus.io, cluster autoscaler, Karpenter, Istio injection, Vault Agent, kubectl, pod deletion cost, bandwidth and `checksum/`) in a workload's own metadata or a CronJob's job template and not in the pod template.
- `ON-TEMPLATE`: Helm hook, Helm resource policy and Argo CD annotations in a pod template or job template.
- `WRONG-KIND`: load balancer, ingress-nginx, AWS Load Balancer Controller, cert-manager, Ingress class and Node annotations on kinds their readers don't read.
- `NON-FUNCTIONAL`: the seccomp alpha annotations, `kubectl.kubernetes.io/default-logs-container`, `karpenter.sh/do-not-evict` and `karpenter.sh/do-not-consolidate`.
- `UNKNOWN`: `nginx.ingress.kubernetes.io/` keys that ingress-nginx v1.15.1 doesn't read, with suggestions; `TYPO` for near misses of known keys and prefixes; `OLD-PREFIX` for `ingress.kubernetes.io/` on nginx Ingresses.
- Exit code 3, with no result, for input that can't be trusted: empty, cut-off, unrendered or unparsable files, failed render output, non-string annotation values and objects missing fields the API server requires.
- `-fail` and `-json` flags, stdin, JSON and `kubectl get -o yaml` input, and the `checking-ignored-annotations` Claude Code skill.
