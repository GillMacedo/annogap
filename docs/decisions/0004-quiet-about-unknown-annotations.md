# 0004: Report only annotations with a known reader

**Decision:** annogap reports an annotation only when its catalog knows the reader and the places it reads, the key was removed by its reader, the key is under `nginx.ingress.kubernetes.io/` (a complete list), or the key is within two edits of a known key. Everything else is counted and left alone, and every catalog entry needs a source in `docs/catalog.md`.

**Why:** any program can read any annotation from any object, so "nothing reads this" can't be proved in general. A short list of readers whose documentation says where they look gives findings people can act on without false alarms. Typo suggestions are limited to two edits and keys of four letters or more, and families with free-form names (Vault, `checksum/`, load balancer prefixes) get none.

**Alternatives:** a long built-in list taken from memory (hard to keep right), or reporting every unknown key (noise on every chart).
