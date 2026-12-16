# Contributing

Thanks for helping. Fork the repo, make your change on a branch, and open a pull request. Only the maintainer merges to `main`.

## Setup

    make test
    make lint

You need Go 1.22 or newer. `make test` runs the tests with `-race`, which needs cgo on some platforms. The tests need no network and no cluster. `make lint` also needs Node and Claude Code. The dev container in `.devcontainer/` sets up all three.

`make cluster` replays the Kubernetes and Helm behavior the messages describe on a real kube-apiserver and controller manager. It needs the binaries listed in `tests/cluster/verify.sh` in a directory named by `KUBEBIN`, and no Docker.

## Pull requests
- PRs go through an automatic check before a person reads them: changes over 30 lines need a linked open issue (`Closes #<number>`), code changes need tests, `make test` must pass, and a PR can have at most 800 changed lines.
- Keep each one to a single change, with tests.
- A new reader or key in `plugin/scripts/catalog.go` needs a link in `docs/catalog.md` to the reader's documentation saying which object and field it reads, or a step in `tests/cluster/verify.sh` that shows it. Add a test with the key in the wrong place and in the right place.
- A new input or required field needs tests that its empty, garbage, cut-off and failed-render versions exit 3.
- Manifests in `examples/` are made up. Real chart output in `tests/testdata/real/` names its chart, version, command and license at the top.
- Update `ROADMAP.md`, the README tables and docs when relevant.
- Releases are automatic: a merge that changes what users install becomes a new version with its changelog line taken from the PR title, so write a title that says what changed for users. Edit `CHANGELOG.md` yourself only if you want different wording. Docs and CI changes wait for the next one.

## Working with AI agents
Agents are welcome. `CLAUDE.md` and `AGENTS.md` have the project's instructions, and `.claude/commands/` has common tasks. Say in your PR that an agent helped, and review the result yourself before submitting. You're responsible for what you submit.

By contributing, you agree that your work is licensed under the MIT License.
