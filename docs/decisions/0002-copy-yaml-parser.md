# 0002: Copy the YAML parser and keep line numbers

**Decision:** copy go.yaml.in/yaml/v2 v2.4.2 into `plugin/scripts` (Apache-2.0 and MIT, notices kept in `YAML_LICENSE`, `YAML_LICENSE.libyaml` and `YAML_NOTICE`) and walk its node tree in `yamlnode.go`. The copy, `yamlnode.go` and most of `load.go` come from GillMacedo/scaleclash (MIT), which made the same choice.

**Why:** the plugin is built from its `.go` files without a module, so it can't import a package. Walking nodes gives each value its line, so findings point at the annotation's line. The v2 parser resolves booleans and numbers the way sigs.k8s.io/yaml, which kubectl uses, does, so `prometheus.io/scrape: true` (unquoted) is seen as the boolean the API server rejects.

**Alternatives:** decoding into maps (no line numbers), or a YAML subset parser (too easy to get wrong on real Helm output).
