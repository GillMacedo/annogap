package main

import "strings"

// place is where an annotation sits in an object.
type place int

const (
	pWorkload    place = iota // a workload's own metadata.annotations
	pJobTemplate              // a CronJob's spec.jobTemplate.metadata.annotations
	pPodTemplate              // spec.template.metadata.annotations of a workload
	pPod                      // a Pod's own metadata.annotations
	pService                  // a Service's metadata.annotations
	pIngress                  // an Ingress's metadata.annotations
	pOther                    // the metadata.annotations of any other kind
)

// placeName describes a place in a message.
func placeName(p place, kind string) string {
	switch p {
	case pWorkload:
		return "the " + kind + "'s own metadata.annotations"
	case pJobTemplate:
		return "spec.jobTemplate.metadata.annotations"
	case pPodTemplate:
		if kind == "CronJob" {
			return "spec.jobTemplate.spec.template.metadata.annotations"
		}
		return "spec.template.metadata.annotations"
	}
	return "metadata.annotations"
}

// group is a set of places that families read.
type group uint

const (
	gPods      group = 1<<pPodTemplate | 1<<pPod
	gTopLevel  group = 1<<pWorkload | 1<<pPod | 1<<pService | 1<<pIngress | 1<<pOther
	gServices  group = 1 << pService
	gIngresses group = 1 << pIngress
)

func (g group) has(p place) bool { return g&(1<<p) != 0 }

// family is a set of annotations that one program reads, from known places.
type family struct {
	id string
	// prefix matches every key under it ("prometheus.io/"); keys matches
	// exact keys. A family uses one or the other.
	prefix string
	keys   []string
	// names are the known keys under prefix, for typo suggestions.
	names []string
	// complete means names lists every key the reader accepts, so any
	// other key under prefix is ignored.
	complete bool
	// noTypo turns off typo suggestions (keys with free-form names).
	noTypo bool
	// sanitized means the reader compares names after replacing every
	// character that isn't a letter or digit with _, as Prometheus does
	// when it turns annotations into __meta_kubernetes_*_annotation_ labels.
	sanitized bool
	readOn    group
	// reader says who reads the annotation and from where.
	reader string
	// lost says what doesn't happen when the reader never sees it.
	lost string
	// fix overrides the default advice for a key in the wrong place.
	fix string
}

func (f *family) matches(key string) bool {
	if f.prefix != "" {
		return strings.HasPrefix(key, f.prefix)
	}
	for _, k := range f.keys {
		if k == key {
			return true
		}
	}
	return false
}

// ingressNginxNames are the annotations ingress-nginx reads under
// nginx.ingress.kubernetes.io/: the documented list
// (docs/user-guide/nginx-configuration/annotations.md) plus the keys its
// annotation parsers register (internal/ingress/annotations), on the main
// branch archived after controller v1.15.1.
var ingressNginxNames = strings.Fields(`affinity affinity-canary-behavior affinity-mode allowlist-source-range
app-root auth-always-set-cookie auth-cache-duration auth-cache-key auth-keepalive auth-keepalive-requests
auth-keepalive-share-vars auth-keepalive-timeout auth-method auth-proxy-set-headers auth-realm
auth-request-redirect auth-response-headers auth-secret auth-secret-type auth-signin auth-signin-redirect-param
auth-snippet auth-tls-error-page auth-tls-match-cn auth-tls-pass-certificate-to-upstream auth-tls-secret
auth-tls-verify-client auth-tls-verify-depth auth-type auth-url backend-protocol canary canary-by-cookie
canary-by-header canary-by-header-pattern canary-by-header-value canary-weight canary-weight-total
client-body-buffer-size configuration-snippet connection-proxy-header cors-allow-credentials cors-allow-headers
cors-allow-methods cors-allow-origin cors-expose-headers cors-max-age custom-headers custom-http-errors
default-backend denylist-source-range disable-proxy-intercept-errors enable-access-log enable-cors
enable-global-auth enable-modsecurity enable-opentelemetry enable-owasp-core-rules enable-rewrite-log
fastcgi-index fastcgi-params-configmap force-ssl-redirect from-to-www-redirect http2-push-preload
limit-allowlist limit-burst-multiplier limit-connections limit-rate limit-rate-after limit-rpm limit-rps
limit-whitelist load-balance mirror-host mirror-request-body mirror-target modsecurity-snippet
modsecurity-transaction-id opentelemetry-operation-name opentelemetry-trust-incoming-span permanent-redirect
permanent-redirect-code preserve-trailing-slash proxy-body-size proxy-buffer-size proxy-buffering
proxy-buffers-number proxy-busy-buffers-size proxy-connect-timeout proxy-cookie-domain proxy-cookie-path
proxy-http-version proxy-max-temp-file-size proxy-next-upstream proxy-next-upstream-timeout
proxy-next-upstream-tries proxy-read-timeout proxy-redirect-from proxy-redirect-to proxy-request-buffering
proxy-send-timeout proxy-ssl-ciphers proxy-ssl-name proxy-ssl-protocols proxy-ssl-secret proxy-ssl-server-name
proxy-ssl-verify proxy-ssl-verify-depth relative-redirects rewrite-target satisfy server-alias server-snippet
service-upstream session-cookie-change-on-failure session-cookie-conditional-samesite-none
session-cookie-domain session-cookie-expires session-cookie-max-age session-cookie-name session-cookie-path
session-cookie-samesite session-cookie-secure ssl-ciphers ssl-passthrough ssl-prefer-server-ciphers
ssl-redirect stream-snippet temporal-redirect temporal-redirect-code upstream-hash-by upstream-hash-by-subset
upstream-hash-by-subset-size upstream-vhost use-port-in-redirects use-regex whitelist-source-range
x-forwarded-prefix`)

const podFix = "move it to spec.template.metadata.annotations"

// families is the catalog. Every reader and place here comes from the
// reader's own documentation; see docs/catalog.md for the sources.
var families = []*family{
	{
		id:        "prometheus",
		prefix:    "prometheus.io/",
		names:     []string{"scrape", "scrape-slow", "port", "path", "scheme", "probe"},
		sanitized: true,
		readOn:    gPods | gServices | gIngresses,
		reader:    "The usual prometheus.io scrape jobs read these from Pods and Services (kubernetes-pods and kubernetes-service-endpoints in the prometheus-community chart)",
		lost:      "so Prometheus doesn't use it for these Pods",
		fix:       podFix + ", or onto the Service",
	},
	{
		id:     "cluster-autoscaler",
		keys:   []string{"cluster-autoscaler.kubernetes.io/safe-to-evict", "cluster-autoscaler.kubernetes.io/safe-to-evict-local-volumes", "cluster-autoscaler.kubernetes.io/enable-ds-eviction", "cluster-autoscaler.kubernetes.io/pod-scale-up-delay"},
		readOn: gPods,
		reader: "The cluster autoscaler reads it from Pods",
		lost:   "so the autoscaler decides about these Pods as if it weren't set",
	},
	{
		id:     "cluster-autoscaler-node",
		keys:   []string{"cluster-autoscaler.kubernetes.io/scale-down-disabled"},
		readOn: 0,
		reader: "The cluster autoscaler reads it from Nodes only",
		lost:   "so it has no effect here",
		fix:    "set it on the Node, or use cluster-autoscaler.kubernetes.io/safe-to-evict: \"false\" in spec.template.metadata.annotations to keep these Pods from being evicted",
	},
	{
		id:     "karpenter",
		keys:   []string{"karpenter.sh/do-not-disrupt"},
		readOn: gPods,
		reader: "Karpenter reads it from Pods and Nodes",
		lost:   "so Karpenter may still disrupt the nodes these Pods run on",
	},
	{
		id:     "istio-inject",
		keys:   []string{"sidecar.istio.io/inject"},
		readOn: gPods,
		reader: "Istio's sidecar injector reads it from Pods (istioctl analyze reports it elsewhere as IST0107)",
		lost:   "so injection follows the namespace setting instead",
	},
	{
		id:     "kubectl-pod",
		keys:   []string{"kubectl.kubernetes.io/default-container"},
		readOn: gPods,
		reader: "kubectl reads it from the Pod",
		lost:   "so kubectl logs and kubectl exec without -c don't use it",
	},
	{
		id:     "kubectl-restart",
		keys:   []string{"kubectl.kubernetes.io/restartedAt"},
		readOn: gPods,
		reader: "kubectl rollout restart sets it in the pod template, and only a change to the pod template rolls out new Pods",
		lost:   "so changing it here doesn't restart anything",
	},
	{
		id:     "pod-deletion-cost",
		keys:   []string{"controller.kubernetes.io/pod-deletion-cost"},
		readOn: gPods,
		reader: "The ReplicaSet controller reads it from each Pod when it scales down",
		lost:   "so it has no effect on which Pods are removed",
	},
	{
		id:     "bandwidth",
		keys:   []string{"kubernetes.io/ingress-bandwidth", "kubernetes.io/egress-bandwidth"},
		readOn: gPods,
		reader: "The bandwidth CNI plugin reads it from the Pod",
		lost:   "so the Pods have no bandwidth limit",
	},
	{
		id:     "vault",
		prefix: "vault.hashicorp.com/",
		noTypo: true,
		readOn: gPods,
		reader: "The Vault Agent Injector watches Pods and reads these from the Pod's metadata",
		lost:   "so no Vault Agent is injected and no secrets are rendered",
	},
	{
		id:     "checksum",
		prefix: "checksum/",
		noTypo: true,
		readOn: gPods,
		reader: "A checksum/ annotation (Helm's \"automatically roll deployments\" pattern) only works in the pod template, because only a change to the pod template rolls out new Pods",
		lost:   "so when the checksum changes the Pods aren't restarted and keep the old config",
	},
	{
		id:     "helm-hook",
		keys:   []string{"helm.sh/hook", "helm.sh/hook-weight", "helm.sh/hook-delete-policy"},
		readOn: gTopLevel,
		reader: "Helm reads hook annotations only from the top-level metadata of each object in the chart",
		lost:   "so Helm installs the object as an ordinary part of the release, not as a hook",
	},
	{
		id:     "helm-policy",
		keys:   []string{"helm.sh/resource-policy"},
		readOn: gTopLevel,
		reader: "Helm reads it only from the top-level metadata of each object in the chart",
		lost:   "so Helm deletes the object on uninstall as usual",
	},
	{
		id:     "argocd",
		keys:   []string{"argocd.argoproj.io/sync-wave", "argocd.argoproj.io/hook", "argocd.argoproj.io/hook-delete-policy", "argocd.argoproj.io/sync-options", "argocd.argoproj.io/compare-options"},
		readOn: gTopLevel,
		reader: "Argo CD reads it from the top-level metadata of each resource it syncs",
		lost:   "so Argo CD ignores it",
	},
	{
		id:     "service-lb",
		prefix: "service.beta.kubernetes.io/",
		noTypo: true,
		readOn: gServices,
		reader: "Cloud load balancer controllers read service.beta.kubernetes.io/ annotations from Services",
		lost:   "so the load balancer is set up without it",
		fix:    "put it on the Service",
	},
	{
		id:     "service-other",
		keys:   []string{"service.kubernetes.io/topology-mode", "service.kubernetes.io/topology-aware-hints", "cloud.google.com/load-balancer-type", "networking.gke.io/load-balancer-type", "cloud.google.com/neg", "cloud.google.com/backend-config", "cloud.google.com/app-protocols"},
		readOn: gServices,
		reader: "It is read from Services",
		lost:   "so it has no effect here",
		fix:    "put it on the Service",
	},
	{
		id:       "ingress-nginx",
		prefix:   "nginx.ingress.kubernetes.io/",
		names:    ingressNginxNames,
		complete: true,
		readOn:   gIngresses,
		reader:   "ingress-nginx reads nginx.ingress.kubernetes.io/ annotations from Ingresses",
		lost:     "so ingress-nginx doesn't apply it",
		fix:      "put it on the Ingress",
	},
	{
		id:     "ingress-class",
		keys:   []string{"kubernetes.io/ingress.class"},
		readOn: gIngresses,
		reader: "Ingress controllers read it from Ingresses (it is deprecated in favor of spec.ingressClassName)",
		lost:   "so it has no effect here",
		fix:    "set spec.ingressClassName on the Ingress",
	},
	{
		id:     "alb",
		prefix: "alb.ingress.kubernetes.io/",
		noTypo: true,
		readOn: gIngresses | gServices,
		reader: "The AWS Load Balancer Controller reads alb.ingress.kubernetes.io/ annotations from Ingresses and the Services they route to",
		lost:   "so the load balancer is set up without it",
		fix:    "put it on the Ingress, or on the Service it routes to",
	},
	{
		id:     "cert-manager",
		keys:   []string{"cert-manager.io/cluster-issuer", "cert-manager.io/issuer", "cert-manager.io/issuer-kind", "cert-manager.io/issuer-group"},
		readOn: gIngresses | 1<<pOther, // and Gateways
		reader: "cert-manager's ingress-shim reads it from Ingresses and Gateways",
		lost:   "so no Certificate is created for it",
		fix:    "put it on the Ingress",
	},
}

// dead are annotations that have no effect anywhere any more.
type deadKey struct {
	prefix bool
	key    string
	why    string
	fix    string
}

var deadKeys = []deadKey{
	{key: "seccomp.security.alpha.kubernetes.io/pod", why: "Kubernetes no longer applies it (the API server only warns that it is \"non-functional in v1.27+\"), so the Pods don't get this seccomp profile", fix: "set securityContext.seccompProfile in the pod spec"},
	{prefix: true, key: "container.seccomp.security.alpha.kubernetes.io/", why: "Kubernetes no longer applies it (the API server only warns that it is \"non-functional in v1.27+\"), so the container doesn't get this seccomp profile", fix: "set securityContext.seccompProfile on the container"},
	{key: "kubectl.kubernetes.io/default-logs-container", why: "kubectl 1.25 and newer ignore it", fix: "use kubectl.kubernetes.io/default-container in the pod template"},
	{key: "karpenter.sh/do-not-evict", why: "Karpenter v1.0 removed it (deprecated since v0.32), so Karpenter may disrupt these Pods' nodes", fix: "use karpenter.sh/do-not-disrupt: \"true\" in the pod template"},
	{key: "karpenter.sh/do-not-consolidate", why: "Karpenter v1.0 removed it (deprecated since v0.32)", fix: "use karpenter.sh/do-not-disrupt: \"true\" on the Pods or Node"},
}

// knows reports whether name, the part of a key after the family's prefix,
// is one of the family's known names. param_* names are Prometheus URL
// parameters.
func (f *family) knows(name string) bool {
	if !f.sanitized {
		return contains(f.names, name)
	}
	n := sanitize(name)
	if strings.HasPrefix(n, "param_") {
		return true
	}
	for _, k := range f.names {
		if sanitize(k) == n {
			return true
		}
	}
	return false
}

func sanitize(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b[i] = '_'
		}
	}
	return string(b)
}

func findDead(key string) *deadKey {
	for i := range deadKeys {
		d := &deadKeys[i]
		if key == d.key || d.prefix && strings.HasPrefix(key, d.key) {
			return d
		}
	}
	return nil
}

func findFamily(key string) *family {
	for _, f := range families {
		if f.matches(key) {
			return f
		}
	}
	return nil
}

// prefixOf returns the part of a family's keys before the slash.
func (f *family) keyPrefix() string {
	if f.prefix != "" {
		return strings.TrimSuffix(f.prefix, "/")
	}
	p, _, _ := strings.Cut(f.keys[0], "/")
	return p
}

// guess returns the known key that key most likely misspells, or "".
func guess(key string) string {
	prefix, name, ok := strings.Cut(key, "/")
	if !ok || len(name) < 3 {
		return ""
	}
	best, bestD := "", 3
	consider := func(cand string, d int) {
		if d < bestD {
			best, bestD = cand, d
		}
	}
	for _, f := range families {
		if f.noTypo {
			continue
		}
		fp := f.keyPrefix()
		pd := 0
		if prefix != fp {
			if len(prefix) < 6 || !strings.Contains(fp, ".") {
				continue
			}
			pd = lev(prefix, fp)
			if pd > 2 {
				continue
			}
		}
		var cands []string
		if f.prefix != "" {
			cands = f.names
		} else {
			for _, k := range f.keys {
				cands = append(cands, strings.TrimPrefix(k, fp+"/"))
			}
		}
		for _, c := range cands {
			d := lev(name, c)
			if pd > 0 && d == 0 {
				consider(fp+"/"+c, pd)
				continue
			}
			if pd == 0 && d > 0 && d <= 2 && len(c) >= 4 {
				consider(fp+"/"+c, d)
			}
		}
		// A misspelled prefix on a family with free-form names.
		if pd > 0 && f.prefix != "" && len(f.names) == 0 {
			consider(fp+"/"+name, pd)
		}
	}
	return best
}

// lev is the Levenshtein distance between a and b.
func lev(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min3(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}
