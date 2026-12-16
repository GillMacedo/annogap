# 0003: Input that can't be trusted exits 3 with no result

**Decision:** annogap prints why and exits 3, with or without `-fail`, when the input is empty, cut off, unrendered, not manifests, the output of a failed command, has an annotation value that isn't a string, or has a workload, Pod, Service or Ingress missing a field the API server requires.

**Why:** a CI step like `helm template ... > rendered.yaml; annogap -fail rendered.yaml` must not pass when the render failed. A failed `helm template` leaves an empty file or an error message, and a truncated file can still parse.

**Limit:** YAML has no end marker, so a file cut exactly between two documents is valid and shorter, and so is one cut inside a list among an object's last fields. `tests/inputs_test.go` cuts the examples after every line and checks that every cut that drops an annotation of the object it falls in is refused, and that accepted cuts report the same findings as the full file up to that line. The header prints the counts for the rest.

**Manifests without annotations** exit 0 and say there was nothing to check. That input is complete and valid, so it isn't refused.
