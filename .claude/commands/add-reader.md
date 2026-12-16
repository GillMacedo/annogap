Add this annotation reader or key to annogap: $ARGUMENTS

1. Find the reader's documentation that says which object (Pod, Service, Ingress, the top-level object) and field it reads the annotation from. Without a source, stop and say so.
2. Add or extend a family in `plugin/scripts/catalog.go`: keys or prefix, `readOn`, `reader`, `lost`, and `fix` if the default advice is wrong.
3. Add the link to `docs/catalog.md` and a row to the README's "Annotations it knows" table.
4. Add unit tests in `plugin/scripts/annogap_test.go`: the key in a wrong place (a finding) and in the right place (quiet).
5. Update `CHANGELOG.md`, then run `make test`.
