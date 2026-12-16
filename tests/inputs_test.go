package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Outputs of failed runs that end up in a file when a pipeline doesn't stop
// on errors, such as helm template > rendered.yaml.
var failedRuns = map[string]string{
	"helm template error": "Error: execution error at (loki/templates/validate.yaml:31:4): You have more than zero replicas configured for both the single binary and simple scalable targets.\n\nUse --debug flag to render out invalid YAML\n",
	"helm schema error":   "Error: values don't meet the specifications of the schema(s) in the following chart(s):\nexternal-dns:\n- at '/policy': got null, want string\n",
	"kustomize error":     "error: accumulating resources: accumulation err='accumulating resources from 'base': '/src/base' must resolve to a file': no such file or directory\n",
	"kubectl error":       "error: error validating \"app.yaml\": error validating data: [apiVersion not set, kind not set]; if you choose to ignore these errors, turn validation off with --validate=false\n",
	"go build error":      "# example.com/shop\n./main.go:12:2: undefined: render\nexit status 1\n",
	"html error page":     "<!DOCTYPE html>\n<html><head><title>502 Bad Gateway</title></head></html>\n",
	"panic":               "panic: runtime error: invalid memory address or nil pointer dereference\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x0]\n",
}

// badVersions returns broken copies of a real file.
func badVersions(t *testing.T, path string) map[string][]byte {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	v := map[string][]byte{
		"empty":                 {},
		"whitespace":            []byte("\n\n   \n"),
		"garbage":               {0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x00, 0xff, 0xfe, 0x00, 0x13},
		"text":                  []byte("lorem ipsum dolor sit amet\n"),
		"first half":            data[:len(data)/2],
		"cut after annotations": cutAfter(t, data, "  annotations:\n"),
		"cut after template":    cutAfter(t, data, "  template:\n"),
		"cut in pod template":   cutAfter(t, data, "    metadata:\n"),
	}
	for k, s := range failedRuns {
		v[k] = []byte(s)
	}
	return v
}

// cutAfter cuts a file after the first line equal to line, at a line break.
func cutAfter(t *testing.T, data []byte, line string) []byte {
	i := strings.Index(string(data), "\n"+line)
	if i < 0 {
		t.Fatalf("no %q line", line)
	}
	return data[:i+1+len(line)]
}

func write(t *testing.T, dir, name string, data []byte) string {
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func expectUntrusted(t *testing.T, what string, args ...string) {
	t.Helper()
	for _, fail := range []bool{false, true} {
		a := args
		if fail {
			a = append([]string{"-fail"}, args...)
		}
		r := runTool(t, a...)
		if r.code != 3 || r.stdout != "" || !strings.Contains(r.stderr, "No result") {
			t.Errorf("%s (-fail %v): exit %d, want 3 with no result\nstdout: %s\nstderr: %s", what, fail, r.code, r.stdout, r.stderr)
		}
	}
}

// Each broken file alone, and next to a real file in either order, for a
// file with findings and a file without.
func TestBrokenInputs(t *testing.T) {
	dir := t.TempDir()
	shop, _ := filepath.Abs("../examples/shop/app.yaml")
	fixed, _ := filepath.Abs("../examples/fixed/app.yaml")
	for _, src := range []string{shop, fixed} {
		base := filepath.Base(filepath.Dir(src))
		for name, data := range badVersions(t, src) {
			p := write(t, dir, base+"-"+strings.ReplaceAll(name, " ", "-")+".yaml", data)
			expectUntrusted(t, base+" "+name, p)
			expectUntrusted(t, base+" "+name+" after a real file", fixed, p)
			expectUntrusted(t, base+" "+name+" before a real file", p, shop)
		}
	}
}

// annotationLines returns the numbers (from 1) of the lines inside
// annotations: blocks, and the line each document starts on.
func annotationLines(lines []string) (ann map[int]bool, docStart []int) {
	ann = map[int]bool{}
	in := -1
	docStart = []int{1}
	for i, l := range lines {
		t := strings.TrimSpace(l)
		indent := len(l) - len(strings.TrimLeft(l, " "))
		if t == "---" {
			docStart = append(docStart, i+2)
			in = -1
			continue
		}
		if in >= 0 && t != "" && indent > in {
			ann[i+1] = true
			continue
		}
		in = -1
		if t == "annotations:" {
			in = indent
		}
	}
	return ann, docStart
}

// A file cut at a line break can still parse. annogap must refuse every cut
// that drops an annotation of the object it falls in, and a cut it accepts
// must report exactly the full file's findings up to that line.
func TestCutAtEveryLine(t *testing.T) {
	dir := t.TempDir()
	for _, src := range []string{"../examples/shop/app.yaml", "../examples/fixed/app.yaml"} {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		full := runTool(t, "-json", strings.TrimPrefix(src, "../"))
		var fullR struct{ Findings []struct{ Line int } }
		if err := json.Unmarshal([]byte(full.stdout), &fullR); err != nil {
			t.Fatal(err)
		}
		lines := strings.SplitAfter(string(data), "\n")
		ann, starts := annotationLines(lines)
		accepted := 0
		for n := 1; n < len(lines); n++ {
			p := write(t, dir, "cut.yaml", []byte(strings.Join(lines[:n], "")))
			r := runTool(t, "-json", p)
			// The document the cut falls in runs from its start to the next.
			end := len(lines)
			for _, s := range starts {
				if s > n {
					end = s - 1
					break
				}
			}
			dropsAnnotation := false
			for l := n + 1; l <= end; l++ {
				if ann[l] {
					dropsAnnotation = true
				}
			}
			if r.code == 3 {
				continue
			}
			if dropsAnnotation {
				t.Errorf("%s cut after line %d drops an annotation but was accepted (exit %d)", src, n, r.code)
				continue
			}
			accepted++
			var got struct{ Findings []struct{ Line int } }
			if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
				t.Fatalf("%s cut after line %d: %v\n%s%s", src, n, err, r.stdout, r.stderr)
			}
			want := 0
			for _, f := range fullR.Findings {
				if f.Line <= n {
					want++
				}
			}
			if len(got.Findings) != want {
				t.Errorf("%s cut after line %d: %d findings, want %d", src, n, len(got.Findings), want)
			}
		}
		if accepted == 0 {
			t.Errorf("%s: no cut was accepted, so this test checks nothing", src)
		}
	}
}

func TestBadPaths(t *testing.T) {
	dir := t.TempDir()
	expectUntrusted(t, "missing path", filepath.Join(dir, "nope.yaml"))
	expectUntrusted(t, "empty directory", dir)
	write(t, dir, "notes.txt", []byte("not yaml\n"))
	expectUntrusted(t, "directory without manifests", dir)
	chart := filepath.Join(dir, "chart")
	os.MkdirAll(filepath.Join(chart, "templates"), 0o755)
	write(t, chart, "Chart.yaml", []byte("apiVersion: v2\nname: x\nversion: 0.1.0\n"))
	expectUntrusted(t, "unrendered chart", chart)
	expectUntrusted(t, "values file", "testdata/meet-values.yaml")
	expectUntrusted(t, "real file and a missing one", "../examples/fixed", filepath.Join(dir, "nope.yaml"))
}
