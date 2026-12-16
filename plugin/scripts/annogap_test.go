package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func check(t *testing.T, manifest string) (*report, error) {
	t.Helper()
	return checkPrefix(t, manifest, defaultNginxPrefix)
}

func checkPrefix(t *testing.T, manifest, nginxPrefix string) (*report, error) {
	t.Helper()
	objs, err := readFile("-", strings.NewReader(manifest))
	if err != nil {
		return nil, err
	}
	return analyze(objs, 1, nginxPrefix)
}

// kinds returns "KIND annotation" for each finding.
func kinds(r *report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Kind+" "+f.Annotation)
	}
	return out
}

func expect(t *testing.T, manifest string, want ...string) *report {
	t.Helper()
	return expectPrefix(t, defaultNginxPrefix, manifest, want...)
}

func expectPrefix(t *testing.T, nginxPrefix, manifest string, want ...string) *report {
	t.Helper()
	r, err := checkPrefix(t, manifest, nginxPrefix)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := kinds(r)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	return r
}

func expectUntrusted(t *testing.T, manifest, contains string) {
	t.Helper()
	_, err := check(t, manifest)
	var u errUntrusted
	if !errors.As(err, &u) {
		t.Fatalf("want an untrusted-input error, got %v", err)
	}
	if !strings.Contains(u.msg, contains) {
		t.Fatalf("error %q doesn't mention %q", u.msg, contains)
	}
}

// deployment builds a Deployment with the given annotation blocks, each
// already indented for its place ("" for none).
func deployment(top, tmpl string) string {
	s := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n"
	if top != "" {
		s += "  annotations:\n" + top
	}
	s += "spec:\n  selector:\n    matchLabels: {app: web}\n  template:\n    metadata:\n      labels: {app: web}\n"
	if tmpl != "" {
		s += "      annotations:\n" + tmpl
	}
	s += "    spec:\n      containers:\n        - name: web\n          image: example.com/web:1\n"
	return s
}

func TestPodAnnotationOnWorkload(t *testing.T) {
	for _, key := range []string{"prometheus.io/scrape", "cluster-autoscaler.kubernetes.io/safe-to-evict",
		"karpenter.sh/do-not-disrupt", "kubectl.kubernetes.io/default-container", "vault.hashicorp.com/agent-inject",
		"checksum/config", "sidecar.istio.io/inject", "controller.kubernetes.io/pod-deletion-cost"} {
		r := expect(t, deployment("    "+key+": \"true\"\n", ""), "ON-WORKLOAD "+key)
		f := r.Findings[0]
		if f.Line != 6 || f.Object != "Deployment web" || !strings.Contains(f.Message, "Fix: move it to spec.template.metadata.annotations") {
			t.Errorf("%s: %+v", key, f)
		}
	}
}

func TestPodAnnotationInTemplateIsQuiet(t *testing.T) {
	expect(t, deployment("", "        prometheus.io/scrape: \"true\"\n        checksum/config: abc\n"))
	// In both places: the template copy works, so nothing to report.
	expect(t, deployment("    prometheus.io/scrape: \"true\"\n", "        prometheus.io/scrape: \"true\"\n"))
}

func TestPodObject(t *testing.T) {
	pod := "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\n  annotations:\n    karpenter.sh/do-not-disrupt: \"true\"\n    helm.sh/hook: test\nspec:\n  containers:\n    - name: c\n      image: x\n"
	expect(t, pod)
}

func TestTopLevelAnnotationInTemplate(t *testing.T) {
	job := "apiVersion: batch/v1\nkind: Job\nmetadata:\n  name: migrate\nspec:\n  template:\n    metadata:\n      annotations:\n        helm.sh/hook: pre-upgrade\n        argocd.argoproj.io/sync-wave: \"-1\"\n    spec:\n      restartPolicy: Never\n      containers:\n        - name: m\n          image: x\n"
	r := expect(t, job, "ON-TEMPLATE helm.sh/hook", "ON-TEMPLATE argocd.argoproj.io/sync-wave")
	if !strings.Contains(r.Findings[0].Message, "not as a hook") {
		t.Error(r.Findings[0].Message)
	}
	good := strings.Replace(job, "spec:\n  template:\n    metadata:\n      annotations:\n        helm.sh/hook: pre-upgrade\n        argocd.argoproj.io/sync-wave: \"-1\"\n", "  annotations:\n    helm.sh/hook: pre-upgrade\n    argocd.argoproj.io/sync-wave: \"-1\"\nspec:\n  template:\n", 1)
	expect(t, good)
}

func TestCronJob(t *testing.T) {
	cj := `apiVersion: batch/v1
kind: CronJob
metadata:
  name: c
spec:
  schedule: "* * * * *"
  jobTemplate:
    metadata:
      annotations:
        cluster-autoscaler.kubernetes.io/safe-to-evict: "false"
        helm.sh/hook: post-install
    spec:
      template:
        metadata:
          annotations:
            prometheus.io/scrape: "true"
        spec:
          restartPolicy: Never
          containers:
            - name: c
              image: x
`
	r := expect(t, cj, "ON-WORKLOAD cluster-autoscaler.kubernetes.io/safe-to-evict", "ON-TEMPLATE helm.sh/hook")
	if !strings.Contains(r.Findings[0].Message, "spec.jobTemplate.spec.template.metadata.annotations") || !strings.Contains(r.Findings[0].Message, "Jobs but not on their Pods") {
		t.Error(r.Findings[0].Message)
	}
	if !strings.Contains(r.Findings[1].Message, "lands on the Jobs") {
		t.Error(r.Findings[1].Message)
	}
}

func service(ann string) string {
	return "apiVersion: v1\nkind: Service\nmetadata:\n  name: s\n  annotations:\n" + ann + "spec:\n  ports: [{port: 80}]\n"
}

func ingress(ann, class string) string {
	return "apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata:\n  name: i\n  annotations:\n" + ann + "spec:\n  ingressClassName: " + class + "\n  rules: []\n"
}

func TestWrongKind(t *testing.T) {
	expect(t, service("    nginx.ingress.kubernetes.io/proxy-body-size: 8m\n    cert-manager.io/cluster-issuer: le\n"),
		"WRONG-KIND nginx.ingress.kubernetes.io/proxy-body-size", "WRONG-KIND cert-manager.io/cluster-issuer")
	expect(t, ingress("    service.beta.kubernetes.io/aws-load-balancer-internal: \"true\"\n", "nginx"),
		"WRONG-KIND service.beta.kubernetes.io/aws-load-balancer-internal")
	expect(t, deployment("    service.beta.kubernetes.io/aws-load-balancer-internal: \"true\"\n    cloud.google.com/neg: '{}'\n", ""),
		"WRONG-KIND service.beta.kubernetes.io/aws-load-balancer-internal", "WRONG-KIND cloud.google.com/neg")
	expect(t, deployment("", "        nginx.ingress.kubernetes.io/ssl-redirect: \"true\"\n"),
		"WRONG-KIND nginx.ingress.kubernetes.io/ssl-redirect")
	expect(t, deployment("    cluster-autoscaler.kubernetes.io/scale-down-disabled: \"true\"\n", ""),
		"WRONG-KIND cluster-autoscaler.kubernetes.io/scale-down-disabled")
}

func TestRightKindIsQuiet(t *testing.T) {
	expect(t, service("    service.beta.kubernetes.io/aws-load-balancer-internal: \"true\"\n    alb.ingress.kubernetes.io/healthcheck-path: /ready\n    prometheus.io/scrape: \"true\"\n    helm.sh/resource-policy: keep\n"))
	expect(t, ingress("    nginx.ingress.kubernetes.io/proxy-read-timeout: \"60\"\n    nginx.ingress.kubernetes.io/whitelist-source-range: 10.0.0.0/8\n    cert-manager.io/cluster-issuer: le\n    alb.ingress.kubernetes.io/scheme: internal\n    kubernetes.io/ingress.class: nginx\n", "nginx"))
	// Other kinds aren't checked for placement.
	expect(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n  annotations:\n    prometheus.io/scrape: \"true\"\n    nginx.ingress.kubernetes.io/ssl-redirect: \"true\"\n")
}

func TestUnknownAndTypos(t *testing.T) {
	r := expect(t, ingress("    nginx.ingress.kubernetes.io/proxy-read-timout: \"60\"\n    nginx.ingress.kubernetes.io/secure-backends: \"true\"\n", "nginx"),
		"UNKNOWN nginx.ingress.kubernetes.io/proxy-read-timout", "UNKNOWN nginx.ingress.kubernetes.io/secure-backends")
	if r.Findings[0].Suggestion != "nginx.ingress.kubernetes.io/proxy-read-timeout" || r.Findings[1].Suggestion != "" {
		t.Errorf("%+v", r.Findings)
	}
	r = expect(t, deployment("", "        prometheus.io/scrap: \"true\"\n        promethues.io/port: \"80\"\n        cluster-autoscaler.kubernetes.io/safe-to-evit: \"true\"\n        helm.sh/hook-wieght: \"1\"\n"),
		"TYPO prometheus.io/scrap", "TYPO promethues.io/port", "TYPO cluster-autoscaler.kubernetes.io/safe-to-evit", "TYPO helm.sh/hook-wieght")
	want := []string{"prometheus.io/scrape", "prometheus.io/port", "cluster-autoscaler.kubernetes.io/safe-to-evict", "helm.sh/hook-weight"}
	for i, f := range r.Findings {
		if f.Suggestion != want[i] {
			t.Errorf("%s: suggestion %q, want %q", f.Annotation, f.Suggestion, want[i])
		}
	}
	// Prometheus compares names after turning - and . into _.
	expect(t, deployment("", "        prometheus.io/scrape_slow: \"true\"\n        prometheus.io/scrape-slow: \"true\"\n        prometheus.io/param_format: prometheus\n"))
	// Keys annogap doesn't know, and free-form families, stay quiet.
	expect(t, deployment("    example.com/owner: team-a\n    fluxcd.io/automated: \"true\"\n", "        vault.hashicorp.com/agent-inject-secret-db: db/creds\n        checksum/secrets: abc\n        app.kubernetes.io/version: \"1\"\n        meta.helm.sh/release-name: x\n"))
}

func TestOldPrefix(t *testing.T) {
	expect(t, ingress("    ingress.kubernetes.io/ssl-redirect: \"true\"\n", "nginx"), "OLD-PREFIX ingress.kubernetes.io/ssl-redirect")
	// haproxy-ingress reads ingress.kubernetes.io/ itself.
	expect(t, ingress("    ingress.kubernetes.io/ssl-redirect: \"true\"\n", "haproxy"))
}

func TestAnnotationsPrefix(t *testing.T) {
	const p = "custom.example.com/"
	// Keys under the custom prefix are checked like nginx.ingress.kubernetes.io/
	// ones: quiet on an Ingress, UNKNOWN when ingress-nginx doesn't read the
	// name, and WRONG-KIND elsewhere.
	expectPrefix(t, p, ingress("    custom.example.com/ssl-redirect: \"true\"\n    custom.example.com/proxy-body-size: 8m\n", "nginx"))
	r := expectPrefix(t, p, ingress("    custom.example.com/proxy-read-timout: \"60\"\n", "nginx"), "UNKNOWN custom.example.com/proxy-read-timout")
	if r.Findings[0].Suggestion != "custom.example.com/proxy-read-timeout" || !strings.Contains(r.Findings[0].Message, "Did you mean custom.example.com/proxy-read-timeout?") {
		t.Errorf("%+v", r.Findings[0])
	}
	r = expectPrefix(t, p, service("    custom.example.com/proxy-body-size: 8m\n"), "WRONG-KIND custom.example.com/proxy-body-size")
	if !strings.Contains(r.Findings[0].Message, "ingress-nginx reads custom.example.com/ annotations from Ingresses") {
		t.Error(r.Findings[0].Message)
	}
	expectPrefix(t, p, deployment("", "        custom.example.com/ssl-redirect: \"true\"\n"), "WRONG-KIND custom.example.com/ssl-redirect")
	// The default and old prefixes aren't read, so on an nginx Ingress they
	// are OLD-PREFIX with the custom prefix as the fix, and elsewhere quiet.
	r = expectPrefix(t, p, ingress("    nginx.ingress.kubernetes.io/ssl-redirect: \"true\"\n    ingress.kubernetes.io/proxy-body-size: 8m\n", "nginx"),
		"OLD-PREFIX nginx.ingress.kubernetes.io/ssl-redirect", "OLD-PREFIX ingress.kubernetes.io/proxy-body-size")
	if r.Findings[0].Suggestion != "custom.example.com/ssl-redirect" || r.Findings[1].Suggestion != "custom.example.com/proxy-body-size" ||
		!strings.Contains(r.Findings[0].Message, "--annotations-prefix=custom.example.com,") {
		t.Errorf("%+v", r.Findings)
	}
	expectPrefix(t, p, ingress("    nginx.ingress.kubernetes.io/ssl-redirect: \"true\"\n    nginx.ingress.kubernetes.io/not-a-key: x\n", "haproxy"))
	expectPrefix(t, p, service("    nginx.ingress.kubernetes.io/proxy-body-size: 8m\n"))
	// With --annotations-prefix=ingress.kubernetes.io the roles swap.
	const old = "ingress.kubernetes.io/"
	expectPrefix(t, old, ingress("    ingress.kubernetes.io/ssl-redirect: \"true\"\n", "nginx"))
	r = expectPrefix(t, old, ingress("    nginx.ingress.kubernetes.io/ssl-redirect: \"true\"\n", "nginx"), "OLD-PREFIX nginx.ingress.kubernetes.io/ssl-redirect")
	if r.Findings[0].Suggestion != "ingress.kubernetes.io/ssl-redirect" {
		t.Errorf("%+v", r.Findings[0])
	}
	// Other families don't change.
	expectPrefix(t, p, deployment("    prometheus.io/scrape: \"true\"\n", ""), "ON-WORKLOAD prometheus.io/scrape")
}

func TestAnnotationsPrefixFlag(t *testing.T) {
	ing := ingress("    custom.example.com/proxy-read-timout: \"60\"\n", "nginx")
	var out, errb bytes.Buffer
	if code := run([]string{"-fail", "-annotations-prefix", "custom.example.com", "-"}, strings.NewReader(ing), &out, &errb); code != 1 || !strings.Contains(out.String(), "UNKNOWN") {
		t.Errorf("custom prefix: exit %d, output %q, stderr %q", code, out.String(), errb.String())
	}
	out.Reset()
	if code := run([]string{"-fail", "-"}, strings.NewReader(ing), &out, &errb); code != 0 {
		t.Errorf("default prefix: exit %d, output %q", code, out.String())
	}
	for _, bad := range []string{"", "custom.example.com/", "a b"} {
		errb.Reset()
		if code := run([]string{"-annotations-prefix", bad, "-"}, strings.NewReader(ing), &out, &errb); code != 2 || !strings.Contains(errb.String(), "not an annotation prefix") {
			t.Errorf("%q: exit %d, stderr %q", bad, code, errb.String())
		}
	}
}

func TestNonFunctional(t *testing.T) {
	expect(t, deployment("", "        seccomp.security.alpha.kubernetes.io/pod: runtime/default\n        container.seccomp.security.alpha.kubernetes.io/web: runtime/default\n        karpenter.sh/do-not-evict: \"true\"\n        kubectl.kubernetes.io/default-logs-container: web\n"),
		"NON-FUNCTIONAL seccomp.security.alpha.kubernetes.io/pod", "NON-FUNCTIONAL container.seccomp.security.alpha.kubernetes.io/web",
		"NON-FUNCTIONAL karpenter.sh/do-not-evict", "NON-FUNCTIONAL kubectl.kubernetes.io/default-logs-container")
}

func TestStats(t *testing.T) {
	r := expect(t, deployment("    prometheus.io/scrape: \"true\"\n    example.com/x: z\n", ""), "ON-WORKLOAD prometheus.io/scrape")
	if r.Stats.Objects != 1 || r.Stats.Annotations != 2 || r.Stats.Families != 1 {
		t.Errorf("%+v", r.Stats)
	}
}

func TestRolloutWithWorkloadRef(t *testing.T) {
	expect(t, "apiVersion: argoproj.io/v1alpha1\nkind: Rollout\nmetadata:\n  name: r\n  annotations:\n    prometheus.io/scrape: \"true\"\nspec:\n  workloadRef:\n    apiVersion: apps/v1\n    kind: Deployment\n    name: web\n",
		"ON-WORKLOAD prometheus.io/scrape")
}

func TestUntrusted(t *testing.T) {
	expectUntrusted(t, deployment("    - a\n", ""), "expected a mapping")
	expectUntrusted(t, deployment("    prometheus.io/scrape: true\n", ""), "must be strings")
	expectUntrusted(t, deployment("    prometheus.io/port: 9090\n", ""), "must be strings")
	expectUntrusted(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: 1\n", "no pod template")
	expectUntrusted(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n", "no spec")
	expectUntrusted(t, "apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  name: c\nspec:\n  schedule: x\n", "jobTemplate")
	expectUntrusted(t, "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec: {}\n", "containers")
	expectUntrusted(t, "apiVersion: v1\nkind: Service\nmetadata:\n  name: s\n", "no spec")
	expectUntrusted(t, "apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata:\n  name: i\n", "no spec")
	expectUntrusted(t, deployment("    a: b\n", "")[:60]+"\n", "")
	expectUntrusted(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  annotations:\n", "cut off")
	expectUntrusted(t, "", "empty")
	expectUntrusted(t, "Error: INSTALLATION FAILED: x\n", "error message")
	expectUntrusted(t, "metadata:\n  name: x\n", "apiVersion and kind")
	expectUntrusted(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ .Values.x }}\n", "")
	// kubectl get -o yaml that matched nothing.
	expectUntrusted(t, "apiVersion: v1\nitems: []\nkind: List\nmetadata:\n  resourceVersion: \"\"\n", "no Kubernetes objects")
	// helm template 2>&1 > file with a warning before the manifests.
	expectUntrusted(t, "WARNING: This chart is deprecated\n---\n"+deployment("", ""), "apiVersion and kind")
	expectUntrusted(t, "Error from server (NotFound): deployments.apps \"web\" not found\n", "error message")
}

func TestJSONInput(t *testing.T) {
	j := `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"web","annotations":{"prometheus.io/scrape":"true"}},
"spec":{"template":{"metadata":{},"spec":{"containers":[{"name":"w","image":"x"}]}}}}
`
	expect(t, j, "ON-WORKLOAD prometheus.io/scrape")
	list := `{"apiVersion":"v1","kind":"List","items":[` + strings.TrimSpace(j) + `]}
`
	expect(t, list, "ON-WORKLOAD prometheus.io/scrape")
}

func TestGuess(t *testing.T) {
	for key, want := range map[string]string{
		"prometheus.io/scrap":                       "prometheus.io/scrape",
		"prometheus.io/scrape":                      "",
		"prometheus.io/job":                         "",
		"nginx.ingress.kubernetes.io/rewrite-targt": "nginx.ingress.kubernetes.io/rewrite-target",
		"nginx.ingress.kubernets.io/rewrite-target": "nginx.ingress.kubernetes.io/rewrite-target",
		"karpenter.sh/do-not-disupt":                "karpenter.sh/do-not-disrupt",
		"example.com/hook":                          "",
		"a/b":                                       "",
		"noslash":                                   "",
	} {
		g := guess(key)
		if key == want {
			continue
		}
		if g != want && !(want == "" && g == key) {
			t.Errorf("guess(%q) = %q, want %q", key, g, want)
		}
	}
	if lev("kitten", "sitting") != 3 || lev("", "abc") != 3 || lev("abc", "abc") != 0 {
		t.Error("lev")
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yaml")
	good := filepath.Join(dir, "good.yaml")
	os.WriteFile(bad, []byte(deployment("    prometheus.io/scrape: \"true\"\n", "")), 0o644)
	os.WriteFile(good, []byte(deployment("", "        prometheus.io/scrape: \"true\"\n")), 0o644)
	for _, c := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{bad}, 0, "1 problem."},
		{[]string{"-fail", bad}, 1, "ON-WORKLOAD"},
		{[]string{"-fail", good}, 0, "Every annotation annogap knows is where its reader looks."},
		{[]string{"-json", bad}, 0, `"kind": "ON-WORKLOAD"`},
		{[]string{"-fail", filepath.Join(dir, "missing.yaml")}, 3, ""},
		{[]string{}, 2, ""},
		{[]string{"-nope"}, 2, ""},
		{[]string{"-version"}, 0, "annogap 0.1.0"},
		{[]string{"-", "-"}, 2, ""},
	} {
		var out, errb bytes.Buffer
		code := run(c.args, strings.NewReader(""), &out, &errb)
		if code != c.code || !strings.Contains(out.String(), c.out) {
			t.Errorf("%v: exit %d, output %q, stderr %q", c.args, code, out.String(), errb.String())
		}
		if code == 3 && (out.Len() != 0 || !strings.Contains(errb.String(), "No result")) {
			t.Errorf("%v: exit 3 must print no result", c.args)
		}
	}
	var out, errb bytes.Buffer
	if code := run([]string{"-fail", "-"}, strings.NewReader("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n"), &out, &errb); code != 0 || !strings.Contains(out.String(), "no annotations to check") {
		t.Errorf("stdin without annotations: %d %q %q", code, out.String(), errb.String())
	}
}

func TestCatalogIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range families {
		if (f.prefix == "") == (len(f.keys) == 0) {
			t.Errorf("%s: set prefix or keys, not both", f.id)
		}
		if f.reader == "" || f.lost == "" || !strings.HasPrefix(f.lost, "so ") {
			t.Errorf("%s: reader and lost are needed", f.id)
		}
		if seen[f.id] {
			t.Errorf("duplicate family %s", f.id)
		}
		seen[f.id] = true
		for _, k := range f.keys {
			if other := findFamily(k); other != f {
				t.Errorf("%s is matched by %s before %s", k, other.id, f.id)
			}
		}
	}
	for _, d := range deadKeys {
		if findFamily(d.key) != nil && !d.prefix {
			// Dead keys are checked first, so a family match is harmless,
			// but it would be confusing.
			t.Errorf("dead key %s is also in a family", d.key)
		}
	}
	if len(ingressNginxNames) != 138 {
		t.Errorf("ingress-nginx list has %d names; update this count only with a source", len(ingressNginxNames))
	}
}
