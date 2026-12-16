package tests

import (
	"strings"
	"testing"
)

// Real chart output, rendered with helm template (see each file's header).
func TestRealCharts(t *testing.T) {
	r := runTool(t, "-fail", "tests/testdata/real/meet.yaml")
	if r.code != 1 || strings.Count(r.stdout, "ON-TEMPLATE  ") != 4 || !strings.Contains(r.stdout, "4 problems.") ||
		!strings.Contains(r.stdout, "Job meet/meet-migrate") || !strings.Contains(r.stdout, "Job meet/meet-superuser") {
		t.Errorf("meet: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, f := range []string{"podinfo.yaml", "ingress-nginx.yaml", "prometheus.yaml"} {
		r := runTool(t, "-fail", "tests/testdata/real/"+f)
		if r.code != 0 || !strings.Contains(strings.Join(strings.Fields(r.stdout), " "), "Every annotation annogap knows is where its reader looks.") {
			t.Errorf("%s: exit %d\n%s%s", f, r.code, r.stdout, r.stderr)
		}
	}
	// All of them together: the meet findings and nothing else.
	r = runTool(t, "-fail", "tests/testdata/real")
	if r.code != 1 || !strings.Contains(r.stdout, "read 4 files") || !strings.Contains(r.stdout, "4 problems.") {
		t.Errorf("directory: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}
