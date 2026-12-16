package main

import (
	"fmt"
	"sort"
	"strings"
)

// Finding kinds.
const (
	kOnWorkload    = "ON-WORKLOAD"
	kOnTemplate    = "ON-TEMPLATE"
	kWrongKind     = "WRONG-KIND"
	kNonFunctional = "NON-FUNCTIONAL"
	kUnknown       = "UNKNOWN"
	kTypo          = "TYPO"
	kOldPrefix     = "OLD-PREFIX"
)

type finding struct {
	Kind       string `json:"kind"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Object     string `json:"object"`
	Annotation string `json:"annotation"`
	Where      string `json:"where"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

type stats struct {
	Files       int `json:"files"`
	Objects     int `json:"objects"`
	Annotations int `json:"annotations"`
	Families    int `json:"annotations_with_known_readers"`
}

type report struct {
	Stats    stats     `json:"stats"`
	Findings []finding `json:"findings"`
}

// workloadKinds have a pod template at spec.template.
var workloadKinds = map[string]bool{"Deployment": true, "StatefulSet": true, "DaemonSet": true,
	"ReplicaSet": true, "ReplicationController": true, "Job": true, "Rollout": true}

// annSet is one annotations mapping: key to its value node.
type annSet struct {
	p    place
	keys []string
	m    map[string]*val
	line int
}

func (a *annSet) has(k string) bool { return a != nil && a.m[k] != nil }

// readAnnotations reads metadata.annotations from md. A missing or null
// mapping gives nil; anything else that isn't a mapping of strings can't be
// applied and is refused.
func readAnnotations(md *val, p place, where, what string) (*annSet, error) {
	a := md.get("annotations")
	if a == nil || a.kind == vNull {
		return nil, nil
	}
	if a.kind != vMap {
		return nil, untrusted("%s: %s is %s, expected a mapping, so the manifest can't be applied", where, what, kindName(a))
	}
	for _, k := range a.keys {
		v := a.m[k]
		if v.kind != vString {
			return nil, untrusted("%s: %s %q (line %d) is %s; annotation values must be strings (quote it), and the API server rejects this manifest", where, what, k, v.line, kindName(v))
		}
	}
	return &annSet{p: p, keys: a.keys, m: a.m, line: a.line}, nil
}

// podSpecOK reports whether a pod template's spec has containers, each
// with the name and image the API server requires.
func podSpecOK(t *val) bool {
	c := t.path("spec", "containers")
	if c == nil || c.kind != vSeq || len(c.items) == 0 {
		return false
	}
	for _, list := range []*val{c, t.path("spec", "initContainers")} {
		if list == nil || list.kind == vNull {
			continue
		}
		if list.kind != vSeq {
			return false
		}
		for _, it := range list.items {
			n, ok1 := it.get("name").str()
			i, ok2 := it.get("image").str()
			if !ok1 || !ok2 || n == "" || i == "" {
				return false
			}
		}
	}
	return true
}

// serviceOK checks the fields of a Service spec the API server requires:
// every port has a port number.
func serviceOK(spec *val) bool {
	ports := spec.get("ports")
	if ports == nil || ports.kind == vNull {
		// Only ExternalName and headless Services can have no ports.
		t, _ := spec.get("type").str()
		ip, _ := spec.get("clusterIP").str()
		return t == "ExternalName" || ip == "None"
	}
	if ports.kind != vSeq {
		return false
	}
	for _, p := range ports.items {
		if p.get("port") == nil || p.get("port").kind != vNumber {
			return false
		}
	}
	return true
}

// backendOK checks an Ingress backend: a service with a name and a port
// number or name, or a resource.
func backendOK(b *val) bool {
	if b == nil || b.kind != vMap {
		return false
	}
	if r := b.get("resource"); r != nil {
		_, ok := r.get("name").str()
		return ok
	}
	svc := b.get("service")
	if n, ok := svc.get("name").str(); !ok || n == "" {
		return false
	}
	port := svc.get("port")
	if port.get("number") != nil {
		return port.get("number").kind == vNumber
	}
	n, ok := port.get("name").str()
	return ok && n != ""
}

// ingressOK checks every path's backend and the default backend.
func ingressOK(spec *val) bool {
	if d := spec.get("defaultBackend"); d != nil && !backendOK(d) {
		return false
	}
	rules := spec.get("rules")
	if rules == nil || rules.kind == vNull {
		return spec.get("defaultBackend") != nil
	}
	if rules.kind != vSeq {
		return false
	}
	for _, r := range rules.items {
		h := r.get("http")
		if h == nil {
			continue
		}
		paths := h.get("paths")
		if paths == nil || paths.kind != vSeq || len(paths.items) == 0 {
			return false
		}
		for _, p := range paths.items {
			if pt, ok := p.get("pathType").str(); !ok || pt == "" || !backendOK(p.get("backend")) {
				return false
			}
		}
	}
	return true
}

// collect returns the annotation sets of an object, checking the fields the
// API requires so a cut-off object is refused.
func collect(o *object) ([]*annSet, error) {
	where := fmt.Sprintf("%s:%d %s %s", o.file, o.line, o.kind, o.name)
	md := o.v.get("metadata")
	top := pOther
	switch {
	case workloadKinds[o.kind] || o.kind == "CronJob":
		top = pWorkload
	case o.kind == "Pod":
		top = pPod
	case o.kind == "Service":
		top = pService
	case o.kind == "Ingress":
		top = pIngress
	}
	var sets []*annSet
	add := func(md *val, p place, what string) error {
		s, err := readAnnotations(md, p, where, what)
		if s != nil {
			sets = append(sets, s)
		}
		return err
	}
	if err := add(md, top, "metadata.annotations"); err != nil {
		return nil, err
	}
	switch top {
	case pWorkload:
		spec := o.v.get("spec")
		if spec == nil || spec.kind != vMap {
			return nil, untrusted("%s has no spec, so it is cut off or incomplete", where)
		}
		var tmpl *val
		what := "spec.template.metadata.annotations"
		if o.kind == "CronJob" {
			jt := spec.get("jobTemplate")
			if jt == nil || jt.kind != vMap {
				return nil, untrusted("%s has no spec.jobTemplate, so it is cut off or incomplete", where)
			}
			if jmd := jt.get("metadata"); jmd != nil && jmd.kind == vMap {
				if err := add(jmd, pJobTemplate, "spec.jobTemplate.metadata.annotations"); err != nil {
					return nil, err
				}
			}
			tmpl = jt.path("spec", "template")
			what = "spec.jobTemplate.spec.template.metadata.annotations"
		} else {
			tmpl = spec.get("template")
			if o.kind == "Rollout" && tmpl == nil && spec.get("workloadRef") != nil {
				return sets, nil // the pod template is in the referenced workload
			}
		}
		if tmpl == nil || tmpl.kind != vMap || !podSpecOK(tmpl) {
			return nil, untrusted("%s has no pod template with containers that each have a name and an image, so it is cut off or incomplete", where)
		}
		if tmd := tmpl.get("metadata"); tmd != nil {
			if tmd.kind != vMap {
				return nil, untrusted("%s: the pod template's metadata is %s, expected a mapping", where, kindName(tmd))
			}
			if err := add(tmd, pPodTemplate, what); err != nil {
				return nil, err
			}
		}
	case pPod:
		if !podSpecOK(o.v) {
			return nil, untrusted("%s has no spec.containers that each have a name and an image, so it is cut off or incomplete", where)
		}
	case pService, pIngress:
		spec := o.v.get("spec")
		if spec == nil || spec.kind != vMap {
			return nil, untrusted("%s has no spec, so it is cut off or incomplete", where)
		}
		if top == pService && !serviceOK(spec) || top == pIngress && !ingressOK(spec) {
			return nil, untrusted("%s has a port or backend without the fields the API server requires, so it is cut off or incomplete", where)
		}
	}
	return sets, nil
}

func (o *object) display() string {
	if o.namespace != "" {
		return o.kind + " " + o.namespace + "/" + o.name
	}
	return o.kind + " " + o.name
}

// ingressClass returns an Ingress's class from spec.ingressClassName or the
// kubernetes.io/ingress.class annotation.
func ingressClass(o *object, top *annSet) string {
	if c, ok := o.v.path("spec", "ingressClassName").str(); ok && c != "" {
		return c
	}
	if top != nil && top.has("kubernetes.io/ingress.class") {
		return top.m["kubernetes.io/ingress.class"].s
	}
	return ""
}

// defaultNginxPrefix is the prefix ingress-nginx reads annotations under
// unless it runs with another --annotations-prefix.
const defaultNginxPrefix = "nginx.ingress.kubernetes.io/"

// analyze checks objs. nginxPrefix is the prefix ingress-nginx reads,
// with its trailing slash.
func analyze(objs []*object, files int, nginxPrefix string) (*report, error) {
	r := &report{Findings: []finding{}}
	r.Stats.Files = files
	r.Stats.Objects = len(objs)
	for _, o := range objs {
		sets, err := collect(o)
		if err != nil {
			return nil, err
		}
		var top, tmpl *annSet
		for _, s := range sets {
			switch s.p {
			case pWorkload, pPod, pService, pIngress, pOther:
				top = s
			case pPodTemplate:
				tmpl = s
			}
		}
		for _, s := range sets {
			for _, k := range s.keys {
				r.Stats.Annotations++
				v := s.m[k]
				f := finding{File: o.file, Line: v.line, Object: o.display(), Annotation: k, Where: placeName(s.p, o.kind)}
				if checkKey(&f, o, s, top, tmpl, k, nginxPrefix) {
					r.Stats.Families++
				}
				if f.Kind != "" {
					r.Findings = append(r.Findings, f)
				}
			}
		}
	}
	sort.SliceStable(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	return r, nil
}

// checkKey fills f when key k in set s has no effect. It reports whether
// annogap knows who reads k. nginxPrefix is the prefix ingress-nginx reads,
// with its trailing slash.
func checkKey(f *finding, o *object, s, top, tmpl *annSet, k, nginxPrefix string) bool {
	// The catalog lists ingress-nginx keys under the default prefix. With
	// another prefix, ck is k under the default prefix, and a key under the
	// default prefix isn't read by ingress-nginx at all.
	ck, foreign := k, false
	if nginxPrefix != defaultNginxPrefix {
		if strings.HasPrefix(k, nginxPrefix) {
			ck = defaultNginxPrefix + strings.TrimPrefix(k, nginxPrefix)
		} else if strings.HasPrefix(k, defaultNginxPrefix) {
			foreign = true
		}
	}
	// withPrefix turns a key from the catalog back into one under nginxPrefix.
	withPrefix := func(key string) string {
		if strings.HasPrefix(key, defaultNginxPrefix) {
			return nginxPrefix + strings.TrimPrefix(key, defaultNginxPrefix)
		}
		return key
	}
	if d := findDead(k); d != nil {
		f.Kind = kNonFunctional
		f.Message = fmt.Sprintf("%s is in %s. %s. Fix: %s.", k, f.Where, upper(d.why), d.fix)
		return true
	}
	fam := findFamily(ck)
	if foreign {
		fam = nil
	}
	if fam != nil && fam.prefix != "" && fam.complete && !fam.knows(strings.TrimPrefix(ck, fam.prefix)) {
		f.Kind = kUnknown
		f.Message = fmt.Sprintf("%s is not an annotation ingress-nginx reads: it is not in the documented list or in the annotation parsers of the last release (controller v1.15.1). ingress-nginx ignores it.", k)
		if g := guess(ck); g != "" {
			f.Suggestion = withPrefix(g)
			f.Message += fmt.Sprintf(" Did you mean %s?", f.Suggestion)
		}
		return true
	}
	if fam != nil && fam.prefix != "" && !fam.noTypo && !fam.knows(strings.TrimPrefix(k, fam.prefix)) {
		if g := guess(k); g != "" && g != k {
			f.Kind = kTypo
			f.Suggestion = g
			f.Message = fmt.Sprintf("%s looks like a misspelling of %s. No reader annogap knows looks for %s, so it most likely has no effect. Fix: rename it to %s.", k, g, k, g)
			return false
		}
	}
	if fam == nil {
		if old := otherNginxPrefix(k, nginxPrefix); s.p == pIngress && old != "" {
			name := strings.TrimPrefix(k, old)
			if contains(ingressNginxNames, name) && strings.Contains(strings.ToLower(ingressClass(o, top)), "nginx") {
				f.Kind = kOldPrefix
				f.Suggestion = nginxPrefix + name
				if nginxPrefix == defaultNginxPrefix {
					f.Message = fmt.Sprintf("%s uses the old ingress.kubernetes.io/ prefix on an Ingress of class %q. ingress-nginx reads nginx.ingress.kubernetes.io/ by default (its --annotations-prefix flag), so it ignores this one. Fix: rename it to %s, unless your controller runs with --annotations-prefix=ingress.kubernetes.io.", k, ingressClass(o, top), f.Suggestion)
				} else {
					f.Message = fmt.Sprintf("%s uses the %s prefix on an Ingress of class %q. annogap was told that ingress-nginx runs with --annotations-prefix=%s, so it reads only %s keys and ignores this one. Fix: rename it to %s.", k, old, ingressClass(o, top), strings.TrimSuffix(nginxPrefix, "/"), nginxPrefix, f.Suggestion)
				}
			}
			return false
		}
		if g := guess(k); g != "" {
			f.Kind = kTypo
			f.Suggestion = g
			f.Message = fmt.Sprintf("%s looks like a misspelling of %s. No reader annogap knows looks for %s, so it most likely has no effect. Fix: rename it to %s.", k, g, k, g)
		}
		return false
	}
	if s.p == pOther || fam.readOn.has(s.p) {
		return true
	}
	fix := fam.fix
	if fix == "" && fam.readOn.has(pPodTemplate) {
		fix = podFix
	}
	if strings.HasPrefix(fix, podFix) {
		fix = podFixFor(o.kind) + strings.TrimPrefix(fix, podFix)
	}
	switch {
	case (s.p == pWorkload || s.p == pJobTemplate) && fam.readOn.has(pPodTemplate):
		if tmpl.has(k) {
			return true // also in the pod template, where it works
		}
		f.Kind = kOnWorkload
		carried := "which the controller doesn't copy to the Pods it creates"
		if s.p == pJobTemplate {
			carried = "which ends up on the Jobs but not on their Pods"
		}
		f.Message = fmt.Sprintf("%s is in %s, %s. %s, %s. Fix: %s.", k, f.Where, carried, fam.reader, fam.lost, fix)
	case (s.p == pPodTemplate || s.p == pJobTemplate) && fam.readOn.has(pWorkload):
		if top.has(k) {
			return true
		}
		f.Kind = kOnTemplate
		f.Message = fmt.Sprintf("%s is in %s, so it lands on the %s, not on the %s itself. %s, %s. Fix: move it to the %s's own metadata.annotations.", k, f.Where, landsOn(s.p), o.kind, fam.reader, fam.lost, o.kind)
	default:
		if fix == "" {
			fix = "move it to an object that reads it"
		}
		reader := fam.reader
		if fam.id == "ingress-nginx" {
			reader = strings.ReplaceAll(reader, defaultNginxPrefix, nginxPrefix)
		}
		f.Kind = kWrongKind
		f.Message = fmt.Sprintf("%s is on a %s (%s). %s, %s. Fix: %s.", k, kindWord(o.kind, s.p), f.Where, reader, fam.lost, fix)
	}
	return true
}

// otherNginxPrefix returns the ingress-nginx prefix k uses when it is one
// ingress-nginx isn't reading (the old ingress.kubernetes.io/, or the
// default when it runs with another prefix), or "".
func otherNginxPrefix(k, nginxPrefix string) string {
	for _, p := range []string{"ingress.kubernetes.io/", defaultNginxPrefix} {
		if p != nginxPrefix && strings.HasPrefix(k, p) {
			return p
		}
	}
	return ""
}

func landsOn(p place) string {
	if p == pJobTemplate {
		return "Jobs"
	}
	return "Pods"
}

func kindWord(kind string, p place) string {
	if p == pPodTemplate {
		return kind + "'s pod template"
	}
	if p == pJobTemplate {
		return "CronJob's job template"
	}
	return kind
}

func podFixFor(kind string) string {
	if kind == "CronJob" {
		return "move it to spec.jobTemplate.spec.template.metadata.annotations"
	}
	return podFix
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
