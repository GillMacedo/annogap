# Examples

- `shop/app.yaml`: a made-up service with one of each finding. `go run ./plugin/scripts examples/shop` reports 12 problems. Its workloads were applied to a real API server in `tests/cluster/verify.sh`.
- `fixed/app.yaml`: the same service with every annotation where its reader looks. annogap stays quiet and exits 0 under `-fail`.
- `testdata/cut.yaml`: `fixed/app.yaml` cut after an `annotations:` line. Exits 3.
- `testdata/failed-render.yaml`: the error a failed `helm template` of the loki chart printed. Exits 3.

All names, images and hosts are made up.
