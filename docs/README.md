# Design documents

Drop the design-phase artifacts here so requirement IDs referenced in code
comments (FR-…) resolve locally:

- `PRD.md` — product requirements
- `FRD.md` — functional requirements (traceability matrix: FR ↔ schema ↔ test)
- `IMPLEMENTATION.md` — architecture, algorithms, contracts
- `erd_v3.dbml` — ERD (paste into dbdiagram.io)

The schema itself lives in `../migrations/000001_baseline.up.sql` and is the
source of truth; anything only described in a document is aspirational until
it lands there or in code.
