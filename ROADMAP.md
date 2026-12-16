# Roadmap

## 0.1.0 (done)
- `ON-WORKLOAD`, `ON-TEMPLATE`, `WRONG-KIND`, `NON-FUNCTIONAL`, `UNKNOWN`, `TYPO` and `OLD-PREFIX` for the readers listed in the README.
- Exit 3 for input that can't be trusted, and a Claude Code skill.

## Next
- More readers, each with a source: Linkerd (`linkerd.io/inject`, `config.linkerd.io/*`), Stakater Reloader, external-dns, Datadog autodiscovery, Kyverno and Gatekeeper exclusions.
- Values for the keys whose format is documented: booleans that must be `"true"` or `"false"`, durations, and `prometheus.io/port` that must be a number.
- Load balancer annotations on a Service that isn't `type: LoadBalancer`.
- ingress-nginx annotations on an Ingress whose class belongs to another controller, once the Traefik and NGINX Gateway Fabric compatibility layers are checked.
- A `-annotations-prefix` flag for ingress-nginx run with a custom prefix.
- A GitHub Action example that renders a chart and runs annogap with `-fail`.

## Not planned
- Changing manifests or talking to a cluster.
- Reporting annotations annogap doesn't know.
