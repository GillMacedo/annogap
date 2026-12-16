# annogap: find Kubernetes annotations that nothing reads

[![CI](https://github.com/GillMacedo/annogap/actions/workflows/ci.yml/badge.svg)](https://github.com/GillMacedo/annogap/actions/workflows/ci.yml) [![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**A Claude Code skill and Go CLI for anyone who writes Kubernetes manifests or Helm charts. It reads rendered manifests and reports annotations in a place where nothing reads them: `prometheus.io/scrape`, `cluster-autoscaler.kubernetes.io/safe-to-evict`, `karpenter.sh/do-not-disrupt`, Vault Agent, `sidecar.istio.io/inject` and `checksum/config` annotations on a Deployment instead of its pod template, `helm.sh/hook` and Argo CD annotations inside a pod template, load balancer annotations on a Deployment, ingress-nginx annotations on a Service, keys ingress-nginx doesn't have, keys Kubernetes and Karpenter stopped reading, and misspelled keys.**

An annotation is a note for some program, and that program only looks on certain objects, in certain places. Anywhere else the note is kept and ignored, with no error and no warning. The Deployment controller doesn't copy a Deployment's own `metadata.annotations` to its Pods, so `prometheus.io/scrape` there never reaches the scrape job that reads Pods. Helm reads `helm.sh/hook` only from an object's top-level metadata, so a hook in a Job's pod template makes the Job an ordinary release resource, and the next `helm upgrade` that changes the Job fails with `spec.template: Invalid value: ... field is immutable` (ritza-co/mijn-bureau-infra pull request 1 describes this on four Jobs). Chart values make it easy: `annotations`, `podAnnotations`, `deploymentAnnotations` and `jobAnnotations` all render somewhere different. `kubeconform` and `helm lint` accept all of these, because any string is a valid annotation. Istio's own `istioctl analyze` reports misplaced Istio annotations (IST0107); my searches found no tool that does the same for the rest.

`annogap` reads rendered manifests (Helm or Kustomize output, plain YAML or JSON, `kubectl get -o yaml`), looks up each annotation in a catalog of who reads it and where, built from each reader's documentation, and reports the ones in the wrong place. It stays quiet about annotations it doesn't know. It never talks to a cluster, and it refuses to give a result when it can't trust the input.

## What you can ask Claude

- "Prometheus doesn't scrape our api Pods, but the Deployment has `prometheus.io/scrape: true`. Why?"
- "Our migration Job doesn't run as a Helm hook, and `helm upgrade` fails with `field is immutable`."
- "The cluster autoscaler keeps evicting the Pods of this CronJob even though we set `safe-to-evict: false`."
- "Review the annotations in this chart before I merge it."
- "Changing `checksum/config` doesn't restart our Pods. What's wrong?"

## Install

As a Claude Code plugin:

    claude plugin marketplace add GillMacedo/annogap
    claude plugin install annogap@annogap-marketplace

Or as a CLI with Go 1.22 or newer. It has no dependencies:

    go run github.com/GillMacedo/annogap/plugin/scripts@v0.1.0 rendered.yaml

From a clone, use `go run ./plugin/scripts`, or `sh plugin/scripts/run.sh` from any folder. Render a chart first with `helm template RELEASE CHART -f values.yaml > rendered.yaml`, or a kustomization with `kubectl kustomize DIR > rendered.yaml`.

## Example

`examples/shop/app.yaml` is a made-up service with one of each mistake. Its Deployment, StatefulSet and CronJob were applied to a real kube-apiserver with the Deployment, StatefulSet, Job and CronJob controllers (see "Tested on"): the Pods they created had none of the annotations reported as `ON-WORKLOAD`.

    $ go run ./plugin/scripts examples/shop
    annogap: read 1 file, 6 objects and 15 annotations, 13 with a reader annogap
    knows. 12 problems.

    ON-WORKLOAD  examples/shop/app.yaml:9  Deployment shop/api
      prometheus.io/scrape is in the Deployment's own metadata.annotations, which
      the controller doesn't copy to the Pods it creates. The usual prometheus.io
      scrape jobs read these from Pods and Services (kubernetes-pods and
      kubernetes-service-endpoints in the prometheus-community chart), so Prometheus
      doesn't use it for these Pods. Fix: move it to
      spec.template.metadata.annotations, or onto the Service.

    ON-WORKLOAD  examples/shop/app.yaml:10  Deployment shop/api
      prometheus.io/port is in the Deployment's own metadata.annotations, which the
      controller doesn't copy to the Pods it creates. The usual prometheus.io scrape
      jobs read these from Pods and Services (kubernetes-pods and
      kubernetes-service-endpoints in the prometheus-community chart), so Prometheus
      doesn't use it for these Pods. Fix: move it to
      spec.template.metadata.annotations, or onto the Service.

    ON-WORKLOAD  examples/shop/app.yaml:11  Deployment shop/api
      checksum/config is in the Deployment's own metadata.annotations, which the
      controller doesn't copy to the Pods it creates. A checksum/ annotation (Helm's
      "automatically roll deployments" pattern) only works in the pod template,
      because only a change to the pod template rolls out new Pods, so when the
      checksum changes the Pods aren't restarted and keep the old config. Fix: move
      it to spec.template.metadata.annotations.

    WRONG-KIND  examples/shop/app.yaml:42  Service shop/api
      nginx.ingress.kubernetes.io/proxy-body-size is on a Service
      (metadata.annotations). ingress-nginx reads nginx.ingress.kubernetes.io/
      annotations from Ingresses, so ingress-nginx doesn't apply it. Fix: put it on
      the Ingress.

    UNKNOWN  examples/shop/app.yaml:59  Ingress shop/api
      nginx.ingress.kubernetes.io/proxy-read-timout is not an annotation
      ingress-nginx reads: it is not in the documented list or in the annotation
      parsers of the last release (controller v1.15.1). ingress-nginx ignores it.
      Did you mean nginx.ingress.kubernetes.io/proxy-read-timeout?

    OLD-PREFIX  examples/shop/app.yaml:60  Ingress shop/api
      ingress.kubernetes.io/ssl-redirect uses the old ingress.kubernetes.io/ prefix
      on an Ingress of class "nginx". ingress-nginx reads
      nginx.ingress.kubernetes.io/ by default (its --annotations-prefix flag), so it
      ignores this one. Fix: rename it to nginx.ingress.kubernetes.io/ssl-redirect,
      unless your controller runs with --annotations-prefix=ingress.kubernetes.io.

    ON-TEMPLATE  examples/shop/app.yaml:88  Job shop/migrate
      helm.sh/hook is in spec.template.metadata.annotations, so it lands on the
      Pods, not on the Job itself. Helm reads hook annotations only from the
      top-level metadata of each object in the chart, so Helm installs the object as
      an ordinary part of the release, not as a hook. Fix: move it to the Job's own
      metadata.annotations.

    ON-TEMPLATE  examples/shop/app.yaml:89  Job shop/migrate
      helm.sh/hook-delete-policy is in spec.template.metadata.annotations, so it
      lands on the Pods, not on the Job itself. Helm reads hook annotations only
      from the top-level metadata of each object in the chart, so Helm installs the
      object as an ordinary part of the release, not as a hook. Fix: move it to the
      Job's own metadata.annotations.

    ON-WORKLOAD  examples/shop/app.yaml:107  CronJob shop/cleanup
      cluster-autoscaler.kubernetes.io/safe-to-evict is in
      spec.jobTemplate.metadata.annotations, which ends up on the Jobs but not on
      their Pods. The cluster autoscaler reads it from Pods, so the autoscaler
      decides about these Pods as if it weren't set. Fix: move it to
      spec.jobTemplate.spec.template.metadata.annotations.

    TYPO  examples/shop/app.yaml:132  StatefulSet shop/worker
      prometheus.io/scrap looks like a misspelling of prometheus.io/scrape. No
      reader annogap knows looks for prometheus.io/scrap, so it most likely has no
      effect. Fix: rename it to prometheus.io/scrape.

    NON-FUNCTIONAL  examples/shop/app.yaml:133  StatefulSet shop/worker
      karpenter.sh/do-not-evict is in spec.template.metadata.annotations. Karpenter
      v1.0 removed it (deprecated since v0.32), so Karpenter may disrupt these Pods'
      nodes. Fix: use karpenter.sh/do-not-disrupt: "true" in the pod template.

    NON-FUNCTIONAL  examples/shop/app.yaml:134  StatefulSet shop/worker
      seccomp.security.alpha.kubernetes.io/pod is in
      spec.template.metadata.annotations. Kubernetes no longer applies it (the API
      server only warns that it is "non-functional in v1.27+"), so the Pods don't
      get this seccomp profile. Fix: set securityContext.seccompProfile in the pod
      spec.

### Correct annotations stay quiet

`examples/fixed/app.yaml` is the same service with every annotation where its reader looks. `go run` turns every failing exit code into 1, so these use `run.sh` to show the real one:

    $ sh plugin/scripts/run.sh -fail examples/fixed 2>&1; echo "exit $?"
    annogap: read 1 file, 6 objects and 16 annotations, 15 with a reader annogap
    knows. Every annotation annogap knows is where its reader looks.
    exit 0

### A real chart

The meet chart in ritza-co/mijn-bureau-infra puts its Helm hooks in the pod templates of two Jobs, rendered with placeholder values (see the file's header):

    $ go run ./plugin/scripts tests/testdata/real/meet.yaml | grep -E '^[A-Z-]+  '
    ON-TEMPLATE  tests/testdata/real/meet.yaml:569  Job meet/meet-migrate
    ON-TEMPLATE  tests/testdata/real/meet.yaml:570  Job meet/meet-migrate
    ON-TEMPLATE  tests/testdata/real/meet.yaml:648  Job meet/meet-superuser
    ON-TEMPLATE  tests/testdata/real/meet.yaml:649  Job meet/meet-superuser

Unchanged charts with many annotations stay quiet:

    $ go run ./plugin/scripts tests/testdata/real/podinfo.yaml tests/testdata/real/ingress-nginx.yaml tests/testdata/real/prometheus.yaml
    annogap: read 3 files, 47 objects and 37 annotations, 31 with a reader annogap
    knows. Every annotation annogap knows is where its reader looks.

### Input it can't trust

A file cut off partway, or the output of a failed `helm template` saved as the manifest, gives no result and exit 3, with or without `-fail`:

    $ sh plugin/scripts/run.sh -fail examples/testdata/cut.yaml 2>&1; echo "exit $?"
    annogap: can't check examples/testdata/cut.yaml. No result:
      examples/testdata/cut.yaml: line 19: the file ends with "annotations:" and no value, so it may be cut off
    exit 3

    $ sh plugin/scripts/run.sh -fail examples/testdata/failed-render.yaml 2>&1; echo "exit $?"
    annogap: can't check examples/testdata/failed-render.yaml. No result:
      examples/testdata/failed-render.yaml: yaml: mapping values are not allowed in this context; the file starts with "Error: execution error at (loki/templates/validate.yaml:31:4): You hav ...", which looks like command output or an error message, not manifests
    exit 3

## Usage

    annogap [-fail] [-json] FILE_OR_DIR... (- for stdin)

- Pass files or directories (every `.yaml`, `.yml` and `.json` below them, skipping hidden folders) or `-` for stdin. Several inputs are read as one set.
- `-fail` exits 1 when there are findings.
- `-json` prints the counts and every finding with its kind, file, line, object, annotation, place, message and suggestion.
- Exit code 2 means bad usage. **Exit code 3 means the input can't be trusted**, with or without `-fail`: a path that doesn't exist, an empty file, a file that isn't UTF-8 text or doesn't end with a newline, YAML or JSON that doesn't parse, command output or an error message instead of manifests, a file that ends with a field annogap reads and no value, an unrendered Helm chart, template or kustomization, a document that isn't a Kubernetes object, an annotation value that isn't a string (the API server rejects it), or a workload, Pod, Service or Ingress missing a field the API server requires. It prints why and no result.

## GitHub Actions

Copy [`examples/github-action.yml`](examples/github-action.yml) to `.github/workflows/annogap.yml` in the repository that holds your chart. It checks out your chart and annogap, sets up Go and Helm, renders the chart into a file, and then checks that file:

```sh
helm template my-release ./charts/my-chart > rendered.yaml
sh .annogap/plugin/scripts/run.sh -fail rendered.yaml
```

Adjust the chart path, release name and any values files in the render step to match your setup. With `-fail`, findings make annogap exit `1` and fail the job. Exit code `3` means the input could not be trusted: the rendered file is empty, is not YAML, or otherwise looks like a failed render, so fix the render step first instead of reading annotation findings from it. Exit code `2` is bad usage.

## What it reports

| Kind | Meaning |
|---|---|
| ON-WORKLOAD | A pod annotation in a workload's own `metadata.annotations` (Deployment, StatefulSet, DaemonSet, ReplicaSet, ReplicationController, Job, CronJob, Argo Rollout) or in a CronJob's `spec.jobTemplate.metadata.annotations`, and not in its pod template. The workload controllers don't copy these to Pods |
| ON-TEMPLATE | A Helm or Argo CD annotation in a pod template (or a CronJob's job template) and not in the object's own metadata |
| WRONG-KIND | An annotation on a kind its reader doesn't read: load balancer annotations on a Deployment or Ingress, ingress-nginx or cert-manager annotations on a Service or workload, `cluster-autoscaler.kubernetes.io/scale-down-disabled` (a Node annotation) on a workload |
| NON-FUNCTIONAL | A key its reader stopped reading: the seccomp alpha annotations, `kubectl.kubernetes.io/default-logs-container`, `karpenter.sh/do-not-evict` and `karpenter.sh/do-not-consolidate` |
| UNKNOWN | A `nginx.ingress.kubernetes.io/` key that ingress-nginx doesn't read, with the closest real key when one is near |
| TYPO | A key one or two edits away from a key annogap knows, including a misspelled prefix such as `promethues.io/` |
| OLD-PREFIX | `ingress.kubernetes.io/` instead of `nginx.ingress.kubernetes.io/` on an Ingress whose class contains "nginx" |

Every kind counts for `-fail`. Annotations annogap doesn't know are counted in the header and never reported.

## Annotations it knows

| Annotations | Read by, from | Source |
|---|---|---|
| `prometheus.io/*` | The prometheus.io scrape jobs, from Pods and Services (Ingresses aren't reported) | `kubernetes-pods` and `kubernetes-service-endpoints` in the prometheus-community chart's config, in `tests/testdata/real/prometheus.yaml` |
| `cluster-autoscaler.kubernetes.io/safe-to-evict`, `safe-to-evict-local-volumes`, `enable-ds-eviction`, `pod-scale-up-delay` | Cluster autoscaler, from Pods | Kubernetes "Well-Known Labels, Annotations and Taints" and the autoscaler FAQ |
| `cluster-autoscaler.kubernetes.io/scale-down-disabled` | Cluster autoscaler, from Nodes | Cluster autoscaler FAQ |
| `karpenter.sh/do-not-disrupt` | Karpenter, from Pods and Nodes | Karpenter disruption docs |
| `sidecar.istio.io/inject` | Istio's injector, from Pods | Istio IST0107 |
| `kubectl.kubernetes.io/default-container`, `restartedAt` | kubectl, from Pods; `kubectl rollout restart` writes `restartedAt` in the pod template | Kubernetes well-known annotations |
| `controller.kubernetes.io/pod-deletion-cost`, `kubernetes.io/ingress-bandwidth`, `egress-bandwidth` | ReplicaSet controller and bandwidth CNI plugin, from Pods | Kubernetes well-known annotations |
| `vault.hashicorp.com/*` | Vault Agent Injector, from Pods | Vault Agent Injector docs |
| `checksum/*` | Nothing; it rolls out new Pods only when it is in the pod template | Helm "Automatically Roll Deployments" tip |
| `helm.sh/hook`, `hook-weight`, `hook-delete-policy`, `resource-policy` | Helm, from each object's top-level metadata | Helm hooks docs |
| `argocd.argoproj.io/sync-wave`, `hook`, `hook-delete-policy`, `sync-options`, `compare-options` | Argo CD, from each resource's top-level metadata | Argo CD sync docs |
| `service.beta.kubernetes.io/*`, `service.kubernetes.io/topology-mode`, `topology-aware-hints`, GKE `cloud.google.com/neg`, `backend-config`, `app-protocols`, `load-balancer-type`, `networking.gke.io/load-balancer-type` | Load balancer and proxy controllers, from Services | Kubernetes well-known annotations, GKE docs |
| `nginx.ingress.kubernetes.io/*` (138 keys) | ingress-nginx, from Ingresses | ingress-nginx annotation docs and annotation parsers, controller v1.15.1 |
| `alb.ingress.kubernetes.io/*` | AWS Load Balancer Controller, from Ingresses and Services | AWS Load Balancer Controller docs |
| `cert-manager.io/cluster-issuer`, `issuer`, `issuer-kind`, `issuer-group` | cert-manager ingress-shim, from Ingresses and Gateways | cert-manager docs |
| `kubernetes.io/ingress.class` | Ingress controllers, from Ingresses | Kubernetes well-known annotations |

`docs/catalog.md` has the links. A new reader needs a source; see CONTRIBUTING.md.

## Limits

- **Only the readers above.** Linkerd, Stakater Reloader, external-dns, Datadog and other controllers aren't in the catalog yet, so their annotations are never reported, in any place. Istio is limited to `sidecar.istio.io/inject`; `istioctl analyze` checks the rest.
- **Only places, not values.** `prometheus.io/port: "http"` in the right place isn't checked, and neither is whether a Service with load balancer annotations has `type: LoadBalancer`.
- **Default reader settings.** A custom Prometheus scrape config can read Deployment metadata through kube-state-metrics or other relabeling, and ingress-nginx can run with another `--annotations-prefix`. annogap assumes the defaults and says so in the messages.
- **Other kinds aren't checked for placement.** Annotations on ConfigMaps, Secrets, CRDs, Gateways and other kinds are only checked for typos and removed keys.
- **The ingress-nginx list is from its last release.** ingress-nginx was archived in 2026 after controller v1.15.1. Forks or older versions may read keys that annogap reports as `UNKNOWN`; `secure-backends`, for example, was removed years ago.
- **A file cut exactly between two documents, or inside a list in an object's last fields, can't be detected.** YAML has no end marker. annogap refuses a file that doesn't end with a newline, ends with a field it reads and no value, or has an object missing a field the API server requires, and a test cuts the examples after every line to check that no cut that drops an annotation is accepted. The header shows how many objects and annotations were read, so you can check the counts.

## FAQ

**Why isn't Prometheus scraping my Pods when the Deployment has `prometheus.io/scrape: "true"`?** The usual `kubernetes-pods` scrape job reads Pod annotations, and the Deployment's own annotations aren't copied to Pods. Put them in `spec.template.metadata.annotations` (in most charts, `podAnnotations`), or on the Service.

**Why does `helm upgrade` fail with `spec.template: Invalid value ... field is immutable` on a Job?** Often because the Job was meant to be a hook but its `helm.sh/hook` annotation is in the pod template, so Helm keeps it as an ordinary resource and tries to patch it. Move the hook annotations to the Job's own metadata, and delete the old Job once.

**Where do pod annotations go in a Deployment?** In `spec.template.metadata.annotations`. `metadata.annotations` is for tools that read the Deployment object itself, such as Helm, Argo CD or Reloader.

**Why doesn't changing `checksum/config` restart my Pods?** A Deployment rolls out new Pods only when its pod template changes. The checksum has to be in `spec.template.metadata.annotations`.

**Does `kubeconform`, `kube-linter` or `helm lint` catch this?** No. Annotations are a map of any strings, so schema validation passes, and kube-linter has no check for where an annotation is. `istioctl analyze` covers Istio's own annotations.

**Does it work with `kubectl get -o yaml`?** Yes, live objects and `List` output are read like manifests.

**Is it an MCP server?** No. It's a skill with Go source and a CLI, so Go is all it needs.

## Tested on

- **A real API server, controllers and Helm,** on Linux arm64 with kube-apiserver, kube-controller-manager and kubectl 1.34.2, etcd 3.6.5 and Helm 3.19.0, with no kubelet or scheduler (Pods are created and stay Pending). `tests/cluster/verify.sh` reruns it with `KUBEBIN` pointing at the binaries, and `tests/cluster/output.txt` is its output; CI doesn't run it. It shows that the Deployment's, StatefulSet's and CronJob's annotations from `examples/shop` don't reach their Pods, that changing `checksum/config` in a Deployment's metadata creates no new ReplicaSet while changing it in the pod template does, that the API server answers the seccomp annotation with a "non-functional in v1.27+" warning, that a Job with `helm.sh/hook` in its pod template is installed as an ordinary resource (no hooks in `helm get hooks`) and its next upgrade fails with `field is immutable`, and that annogap reads the live objects from `kubectl get -o yaml`.
- **Real charts, 2026-12-16,** rendered with Helm 3.19.0 and default values unless noted. The meet chart (ritza-co/mijn-bureau-infra, commit f819a7d) gives 4 `ON-TEMPLATE` findings, which I checked by reading its `templates/job-migrate.yaml` and `job-superuser.yaml`. These stay quiet: podinfo 7.0.0, ingress-nginx 4.15.1 (metrics on), prometheus 31.3.0, kube-prometheus-stack, grafana, argo-cd 10.20.12, argo-rollouts, argo-workflows, cert-manager v1.21.3, vault, gitlab-runner, keycloakx, oauth2-proxy, airflow and superset. cluster-autoscaler has no annotations, which the header says. loki and external-dns failed to render and left empty files, which exit 3. Four of these renders are in `tests/testdata/real/` and tested.
- **Bad input exits 3:** every input, alone and next to a real file in either order, replaced in turn by an empty file, whitespace, binary garbage, plain text, its first half, cuts after `annotations:`, `template:` and a pod template's `metadata:`, and the output of a failed `helm template` (two real messages), `kubectl kustomize`, `kubectl apply`, `go build`, a Go panic and an HTML error page, with and without `-fail`. Also missing paths, empty directories, unrendered charts and templates, a values file, annotations that are a list or a number, and missing required fields. The examples are cut after every line, as described under Limits.
- The unit and integration tests pass with Go 1.27.4 (with `-race`) and Go 1.22 on Linux arm64.

Not tested: the controllers that read the annotations (Prometheus, the cluster autoscaler, Karpenter, Istio, Vault, ingress-nginx, the AWS Load Balancer Controller, cert-manager and Argo CD weren't run; their behavior comes from their documentation and, for Prometheus, from the rendered chart config), Kubernetes versions other than 1.34.2, Windows and macOS, a fresh Claude session using the skill, and `go run ...@v0.1.0`, which needs the published tag.

## Contributing

Contributions are welcome, from people and from people working with AI agents. See [CONTRIBUTING.md](CONTRIBUTING.md). Good first issues are [listed here](https://github.com/GillMacedo/annogap/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22).

### How pull requests work

1. **Open a PR.** Fork the repo, work on a branch, and keep it to one change. Write a title that says what changes for users, because it becomes the changelog line: `feat:` goes under Added and `fix:` under Fixed.
2. **Automatic check.** Code changes need tests, and `make test` must pass. Changes over 30 lines need a linked open issue (`Closes #<number>`), and a PR can have at most 800 changed lines. If something is missing, a comment tells you what to fix.
3. **Review.** Claude reviews each PR automatically. Code PRs also get a security review and are tested in a sandbox. The review then merges the PR or asks for changes, and a small problem may become a follow-up issue instead. A PR with no new commit 14 days after a change request is closed, and you can reopen it. PRs that change CI, agent settings, npm or Python dependencies, vendored code or build files can't be merged this way, and a comment says so. The same goes for anything the security review doesn't clear.
4. **Release.** A merge that changes what users install becomes a new version within about two hours, with a GitHub Release and, if the project has one, its npm package. Docs and CI changes wait for the next release.

## AI disclosure

This project was largely generated with Claude Code and reviewed by its maintainer.

## About me

I'm Giulliano Macedo, and I build developer tools at GoTech Solutions. Follow along or get in touch:

- GitHub: [GillMacedo](https://github.com/GillMacedo)
- LinkedIn: [giulliano](https://www.linkedin.com/in/giulliano/)
- X: [@giumacedo](https://x.com/giumacedo)

If `annogap` saved you some prompts, a star helps others find it.

---

Built by [Giulliano Macedo](https://github.com/GillMacedo), GoTech Solutions · [LinkedIn](https://www.linkedin.com/in/giulliano/) · [X](https://x.com/giumacedo)
