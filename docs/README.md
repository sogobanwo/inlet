# Design documents

# Engineering & Design Documentation

This directory contains the core specifications and architectural designs for the Stellar Ingester service. Code comments referencing `FR-XX` IDs or `IMPLEMENTATION §X` sections map directly to these files.

## Core Artifacts

- [Product Requirement Document (PRD)](PRD.md) — Product scope, goals, and target metrics.
- [Functional Requirements Document (FRD)](FRD.md) — Core functional specs, edge cases, and `FR-XX` reference mappings.
- [Implementation Specification](IMPLEMENTATION.md) — Technical architecture, state machine logic, and runbooks.
- [Database Schema (ERD)](erd_v3.dbml) — DBML specification of the Postgres v3 storage schema layout.

The schema itself lives in `../migrations/000001_baseline.up.sql` and is the
source of truth; anything only described in a document is aspirational until
it lands there or in code.
