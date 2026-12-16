package tests

import (
	"strings"
	"testing"
)

func TestShopHasTwelveProblems(t *testing.T) {
	r := runTool(t, "-fail", "examples/shop")
	if r.code != 1 {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, want := range []string{
		"ON-WORKLOAD  examples/shop/app.yaml:9  Deployment shop/api",
		"ON-WORKLOAD  examples/shop/app.yaml:10  Deployment shop/api",
		"ON-WORKLOAD  examples/shop/app.yaml:11  Deployment shop/api",
		"WRONG-KIND  examples/shop/app.yaml:42  Service shop/api",
		"UNKNOWN  examples/shop/app.yaml:59  Ingress shop/api",
		"OLD-PREFIX  examples/shop/app.yaml:60  Ingress shop/api",
		"ON-TEMPLATE  examples/shop/app.yaml:88  Job shop/migrate",
		"ON-TEMPLATE  examples/shop/app.yaml:89  Job shop/migrate",
		"ON-WORKLOAD  examples/shop/app.yaml:107  CronJob shop/cleanup",
		"TYPO  examples/shop/app.yaml:132  StatefulSet shop/worker",
		"NON-FUNCTIONAL  examples/shop/app.yaml:133  StatefulSet shop/worker",
		"NON-FUNCTIONAL  examples/shop/app.yaml:134  StatefulSet shop/worker",
		"12 problems.",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in\n%s", want, r.stdout)
		}
	}
	// Annotations in the right place stay out of the report.
	for _, quiet := range []string{"default-container", "aws-load-balancer-internal", "cert-manager.io"} {
		if strings.Contains(r.stdout, quiet) {
			t.Errorf("%s is where its reader looks and must not be reported\n%s", quiet, r.stdout)
		}
	}
}

func TestFixedIsQuiet(t *testing.T) {
	r := runTool(t, "-fail", "examples/fixed")
	if r.code != 0 || !strings.Contains(strings.Join(strings.Fields(r.stdout), " "), "Every annotation annogap knows is where its reader looks.") {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// The chart used against a real kube-apiserver and Helm in tests/cluster.
func TestClusterChart(t *testing.T) {
	r := runTool(t, "-fail", "tests/cluster/chart/templates/job.yaml")
	if r.code != 3 || !strings.Contains(r.stderr, "unrendered") {
		t.Errorf("an unrendered template must exit 3: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}
