---
name: checking-ignored-annotations
description: Finds Kubernetes annotations that nothing reads where they are. Use when the user asks why Prometheus doesn't scrape Pods that have prometheus.io/scrape, why a Helm hook Job runs as an ordinary resource or an upgrade fails with "spec.template ... field is immutable", why the cluster autoscaler or Karpenter evicts Pods marked safe-to-evict or do-not-disrupt, why a Vault Agent isn't injected, why a checksum/config annotation doesn't restart Pods, why an ingress-nginx or load balancer annotation has no effect, or asks for a review of Kubernetes manifests, a Helm chart, a kustomization or a pull request that adds or moves annotations.
---

# Checking annotations nothing reads

An annotation does nothing by itself. A controller or tool has to look for it, on a certain kind of object and in a certain place, and every other copy is ignored without an error. The Deployment, StatefulSet, DaemonSet, Job and CronJob controllers don't copy a workload's own `metadata.annotations` to its Pods, so pod annotations there (`prometheus.io/scrape`, `cluster-autoscaler.kubernetes.io/safe-to-evict`, `karpenter.sh/do-not-disrupt`, Vault Agent annotations, `checksum/config`) have no effect. Helm and Argo CD read their annotations only from an object's top-level metadata, so `helm.sh/hook` in a pod template makes the Job an ordinary resource. Service annotations on a Deployment and ingress-nginx annotations on a Service are ignored too, and so are misspelled or removed keys.

## Run the tool

annogap reads rendered manifests, so render first:

    helm template RELEASE CHART -f values.yaml > /tmp/rendered.yaml
    sh "${CLAUDE_PLUGIN_ROOT}/scripts/run.sh" /tmp/rendered.yaml

Use `kubectl kustomize DIR` for a kustomization. Plain YAML or JSON files, directories and `kubectl get -o yaml` output can be passed as they are, and `-` reads stdin. Add `-json` for structured output.

Exit codes: 0 done, 1 with `-fail` when there are findings, 2 bad usage, 3 the input can't be trusted. With exit 3, show the user the reason (an empty, cut-off or unrendered file, the output of a failed helm template, an object missing fields the API server requires, or an annotation value that isn't a string) and stop. Never report a clean result from an exit 3 run.

## Read the result

- `ON-WORKLOAD`: a pod annotation in a workload's own metadata (or a CronJob's `jobTemplate.metadata`). Move it to the pod template.
- `ON-TEMPLATE`: a Helm or Argo CD annotation in a pod template. Move it to the object's own metadata.
- `WRONG-KIND`: a Service, Ingress, cert-manager or Node annotation on a kind its reader doesn't read.
- `NON-FUNCTIONAL`: a key Kubernetes, kubectl or Karpenter stopped reading. The message names the replacement.
- `UNKNOWN`: a `nginx.ingress.kubernetes.io/` key that ingress-nginx doesn't have, often with a suggestion.
- `TYPO`: a key one or two letters away from a known one.
- `OLD-PREFIX`: `ingress.kubernetes.io/` on an nginx Ingress, which ingress-nginx ignores unless it runs with `--annotations-prefix=ingress.kubernetes.io`.

## Then

1. For a chart, find the template or values key that renders the annotation (`podAnnotations` versus `annotations` or `deploymentAnnotations` is the usual cause) and suggest the change there.
2. For `ON-TEMPLATE` Helm hooks, warn that the release already holds the Job as an ordinary resource: the next upgrade that changes the Job's pod template fails with `field is immutable` until the Job is deleted or the hook annotations are moved.
3. Ask before editing files.

## Don't

- Don't edit manifests or run kubectl or helm against a cluster unless the user asks.
- Don't say every annotation works because annogap found nothing. It knows a fixed list of readers (see the README), it doesn't check values, and readers configured differently (a custom Prometheus scrape config, ingress-nginx with another `--annotations-prefix`) can read other places.
- Don't report keys annogap doesn't know as wrong. It stays quiet about them on purpose.
