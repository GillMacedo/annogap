# Sources for the catalog

Every family in `plugin/scripts/catalog.go` comes from one of these. Links were read on 2026-12-16.

| Family | What the source says | Source |
|---|---|---|
| `prometheus.io/*` | The `kubernetes-pods` jobs relabel from `__meta_kubernetes_pod_annotation_prometheus_io_*` and the `kubernetes-service-endpoints` jobs from `__meta_kubernetes_service_annotation_prometheus_io_*` (`scrape`, `scrape_slow`, `path`, `port`, `scheme`, `param_*`, and `probe` for services) | The prometheus-community `prometheus` chart 31.3.0 config, rendered in `tests/testdata/real/prometheus.yaml` |
| `cluster-autoscaler.kubernetes.io/safe-to-evict`, `enable-ds-eviction` | Used on: Pod | https://kubernetes.io/docs/reference/labels-annotations-taints/ |
| `cluster-autoscaler.kubernetes.io/safe-to-evict-local-volumes`, `pod-scale-up-delay`, `scale-down-disabled` | Pod annotations; `scale-down-disabled` is set on Nodes | https://github.com/kubernetes/autoscaler/blob/master/cluster-autoscaler/FAQ.md |
| `karpenter.sh/do-not-disrupt` | Set on the pod (the example puts it in `spec.template.metadata.annotations`) or the node | https://karpenter.sh/docs/concepts/disruption/ |
| `karpenter.sh/do-not-evict`, `do-not-consolidate` | Removed in v1.0.0, deprecated in v0.32.0, replaced by `do-not-disrupt` | https://karpenter.sh/v1.0/upgrading/v1-migration/ |
| `sidecar.istio.io/inject` | IST0107: "Misplaced annotation: sidecar.istio.io/inject can only be applied to Pod" | https://istio.io/latest/docs/reference/config/analysis/ist0107/ |
| `kubectl.kubernetes.io/default-container`, `default-logs-container`, `restartedAt` | The default container for a Pod; `default-logs-container` is ignored by Kubernetes 1.25 and newer; `restartedAt` is used on workloads' pod templates and Pods | https://kubernetes.io/docs/reference/labels-annotations-taints/ |
| `controller.kubernetes.io/pod-deletion-cost`, `kubernetes.io/ingress-bandwidth`, `egress-bandwidth` | Used on: Pod | https://kubernetes.io/docs/reference/labels-annotations-taints/ |
| `seccomp.security.alpha.kubernetes.io/pod`, `container.seccomp.security.alpha.kubernetes.io/*` | Non-functional; the API server warns "non-functional in v1.27+" (shown in `tests/cluster/output.txt`) | https://kubernetes.io/docs/reference/labels-annotations-taints/ |
| `vault.hashicorp.com/*` | The injector handles Pod events and looks for `vault.hashicorp.com/agent-inject` in the Pod's metadata | https://developer.hashicorp.com/vault/docs/deploy/kubernetes/injector |
| `checksum/*` | A convention: a checksum in the pod template's annotations rolls the Deployment when the config changes. Only a pod template change creates a new ReplicaSet, shown in `tests/cluster/output.txt` | https://helm.sh/docs/howto/charts_tips_and_tricks/#automatically-roll-deployments |
| `helm.sh/hook`, `hook-weight`, `hook-delete-policy`, `resource-policy` | Hooks and the resource policy are annotations in a template's top-level metadata; shown with Helm 3.19.0 in `tests/cluster/output.txt` | https://helm.sh/docs/topics/charts_hooks/ and https://helm.sh/docs/howto/charts_tips_and_tricks/#tell-helm-not-to-uninstall-a-resource |
| `argocd.argoproj.io/sync-wave`, `hook`, `hook-delete-policy`, `sync-options`, `compare-options` | Annotations on the resources Argo CD syncs | https://argo-cd.readthedocs.io/en/stable/user-guide/sync-waves/ and https://argo-cd.readthedocs.io/en/stable/user-guide/sync-options/ |
| `service.beta.kubernetes.io/*`, `service.kubernetes.io/topology-mode`, `topology-aware-hints` | Used on: Service | https://kubernetes.io/docs/reference/labels-annotations-taints/ |
| `cloud.google.com/neg`, `backend-config`, `app-protocols`, `load-balancer-type`, `networking.gke.io/load-balancer-type` | Service annotations | https://cloud.google.com/kubernetes-engine/docs/how-to/container-native-load-balancing and https://cloud.google.com/kubernetes-engine/docs/concepts/service-load-balancer-parameters |
| `nginx.ingress.kubernetes.io/*` | Ingress annotations. The 138 keys are the 130 in the docs plus 8 that the annotation parsers register (`allowlist-source-range`, `disable-proxy-intercept-errors`, `fastcgi-index`, `fastcgi-params-configmap`, `limit-allowlist`, `opentelemetry-operation-name`, `relative-redirects`, `use-port-in-redirects`), on the main branch archived after controller v1.15.1 | https://github.com/kubernetes/ingress-nginx/blob/main/docs/user-guide/nginx-configuration/annotations.md |
| `alb.ingress.kubernetes.io/*` | Ingress annotations, some of which can also be set on Services | https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/guide/ingress/annotations/ |
| `cert-manager.io/cluster-issuer`, `issuer`, `issuer-kind`, `issuer-group` | ingress-shim watches Ingress and Gateway resources with these annotations | https://cert-manager.io/docs/usage/ingress/ |
| `kubernetes.io/ingress.class` | Used on: Ingress (deprecated) | https://kubernetes.io/docs/reference/labels-annotations-taints/ |
