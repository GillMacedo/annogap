# annogap

Claude Code skill and Go CLI that reads rendered Kubernetes manifests and reports annotations in a place where nothing reads them: pod annotations on a workload's own metadata, Helm and Argo CD annotations in a pod template, Service and Ingress annotations on the wrong kind, keys ingress-nginx doesn't read, removed keys and typos.

## Architecture
`plugin/scripts/` holds the tool, standard library only, built by `run.sh` or `go run ./plugin/scripts`. `yaml_*.go` is go.yaml.in/yaml/v2 copied in (see `docs/decisions/0002-copy-yaml-parser.md`), and `yamlnode.go` turns its nodes into values with line numbers. `load.go` lists files, parses them and refuses input that can't be trusted. `catalog.go` is the list of annotation families: who reads them and from where. `check.go` finds each object's annotation sets (own metadata, pod template, job template), validates the fields the API server requires, and builds findings. `main.go` has flags, exit codes and text output. `plugin/skills/checking-ignored-annotations/SKILL.md` tells Claude how to use it. See `docs/architecture.md`.

## Commands
- `make test`: gofmt, vet, unit tests and integration tests in `tests/` (with `-race`). The README's `$ ` lines are run by `tests/readme_test.go`.
- `make lint`: plugin and marketplace validation
- `make demo`: run on the examples
- `make cluster`: replays the Kubernetes and Helm behavior the messages describe on a real kube-apiserver (needs `KUBEBIN`, see `tests/cluster/verify.sh`)

## Conventions
- Standard library only. The tool reads files and never talks to a cluster.
- Every entry in `catalog.go` needs a source in `docs/catalog.md`: the reader's documentation, or a run that shows it. Don't add a reader from memory.
- annogap stays quiet about annotations it doesn't know. A finding needs a known reader, a known removed key, or a near match to a known key.
- Unknown is never clean: input that can't be trusted exits 3 with no result. Every new input or required field needs tests for its empty, garbage, cut-off and failed-render versions.
- Exit codes are part of the interface: 0, 1 with `-fail`, 2 usage, 3 untrusted.

## Do and don't
- Do say in each message who reads the annotation, what happens because it doesn't, and how to fix it.
- Don't claim a finding on a real chart in the README without reading its template.

## Definition of done
`make test` and `make lint` pass, and `ROADMAP.md`, `CHANGELOG.md`, `docs/catalog.md` and the README tables are updated when relevant.
