// Command annogap reads rendered Kubernetes manifests and reports
// annotations that nothing reads where they are: pod annotations on a
// Deployment's own metadata, Helm and Argo CD annotations in a pod template,
// Service and Ingress annotations on the wrong kind, annotations Kubernetes
// or Karpenter stopped reading, keys ingress-nginx doesn't know, and
// misspelled keys.
//
// It reads files only. Exit codes: 0 done, 1 findings with -fail, 2 bad
// usage, 3 input that can't be trusted.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("annogap", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fail := fs.Bool("fail", false, "exit 1 when there are findings")
	asJSON := fs.Bool("json", false, "print JSON")
	showVersion := fs.Bool("version", false, "print the version and exit")
	prefix := fs.String("annotations-prefix", strings.TrimSuffix(defaultNginxPrefix, "/"), "the prefix ingress-nginx reads annotations under (its --annotations-prefix flag)")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: annogap [-fail] [-json] [-annotations-prefix PREFIX] FILE_OR_DIR... (- for stdin)\n\nReports Kubernetes annotations that nothing reads where they are.\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "annogap", version)
		return 0
	}
	if *prefix == "" || strings.ContainsAny(*prefix, "/ \t\n") {
		fmt.Fprintf(stderr, "annogap: -annotations-prefix %q is not an annotation prefix: give it as ingress-nginx's --annotations-prefix takes it, such as nginx.ingress.kubernetes.io\n", *prefix)
		return 2
	}
	paths := fs.Args()
	if len(paths) == 0 {
		fmt.Fprintln(stderr, "annogap: give the rendered manifests to check: files, directories or - for stdin")
		fs.Usage()
		return 2
	}
	r, err := load(paths, stdin, *prefix+"/")
	if err != nil {
		var u errUntrusted
		if errors.As(err, &u) {
			fmt.Fprintf(stderr, "annogap: can't check %s. No result:\n  %s\n", strings.Join(paths, " "), strings.ReplaceAll(u.msg, "\n", "\n  "))
			return 3
		}
		fmt.Fprintf(stderr, "annogap: %v\n", err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(r)
	} else {
		writeText(stdout, r)
	}
	if *fail && len(r.Findings) > 0 {
		return 1
	}
	return 0
}

func load(paths []string, stdin io.Reader, nginxPrefix string) (*report, error) {
	stdinUsed := 0
	for _, p := range paths {
		if p == "-" {
			stdinUsed++
		}
	}
	if stdinUsed > 1 {
		return nil, errors.New("stdin (-) can be given only once")
	}
	files, err := listFiles(paths)
	if err != nil {
		return nil, err
	}
	var objs []*object
	for _, f := range files {
		got, err := readFile(f, stdin)
		if err != nil {
			return nil, err
		}
		objs = append(objs, got...)
	}
	return analyze(objs, len(files), nginxPrefix)
}

func writeText(w io.Writer, r *report) {
	s := r.Stats
	head := fmt.Sprintf("annogap: read %s, %s and %s, %d with a reader annogap knows.",
		plural(s.Files, "file", "files"), plural(s.Objects, "object", "objects"), plural(s.Annotations, "annotation", "annotations"), s.Families)
	switch {
	case s.Annotations == 0:
		head += " There were no annotations to check."
	case len(r.Findings) == 0:
		head += " Every annotation annogap knows is where its reader looks."
	default:
		head += " " + plural(len(r.Findings), "problem.", "problems.")
	}
	fmt.Fprintln(w, wrap(head, 80, ""))
	for _, f := range r.Findings {
		fmt.Fprintf(w, "\n%s  %s:%d  %s\n", f.Kind, f.File, f.Line, f.Object)
		fmt.Fprintln(w, wrap(f.Message, 80, "  "))
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// wrap breaks text into lines of at most width characters, indenting each
// line with indent.
func wrap(text string, width int, indent string) string {
	var b strings.Builder
	line := indent
	for _, word := range strings.Fields(text) {
		if len(line) > len(indent) && len(line)+1+len(word) > width {
			b.WriteString(line)
			b.WriteByte('\n')
			line = indent
		}
		if len(line) > len(indent) {
			line += " "
		}
		line += word
	}
	b.WriteString(line)
	return b.String()
}
