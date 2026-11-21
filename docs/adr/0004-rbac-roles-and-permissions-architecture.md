# ADR 0004: RBAC Migration Path: Roles and Permissions Architecture

## Status
Proposed

## Date
2026-11-21

## Context & Problem Statement
Inlet currently enforces administrative access via a single column on `admin_users` constrained by `CHECK (role IN ('superadmin', 'ops', 'support', 'read_only'))` (migrations/000001_baseline.sql:447, PRD P2-3). Route guards (`RequireAdminRole`) check this string during request routing.

As operations expand, staff responsibilities require granular privilege boundaries (e.g., separating chain halt controls from KYC status updates, or customer support viewing versus case resolution). 

We need a zero-downtime, lossless migration path to a relational Role-Based Access Control (RBAC) model that:
1. Replaces the four-role CHECK column with normalized `roles`, `permissions`, and `admin_user_roles` tables.
2. Preserves the audit trail (`admin_audit_log`) and attribution without modifying or breaking foreign keys (`admin_user_id REFERENCES admin_users(id) ON DELETE RESTRICT`).
3. Maintains the deactivate-not-delete policy (T18).
4. Enables zero-downtime cutover without locking active admin sessions.

---

## Schema Design

### 1. New Relational RBAC Tables
```sql
-- Distinct system permissions (fine-grained resource actions)
CREATE TABLE permissions (
    id          VARCHAR(64) PRIMARY KEY, -- e.g. 'chain:halt', 'case:resolve', 'customer:kyc_edit', 'staff:manage'
    description TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Roles grouping permissions
CREATE TABLE roles (
    id          VARCHAR(32) PRIMARY KEY, -- 'superadmin', 'ops', 'support', 'read_only', plus custom roles
    name        VARCHAR(64) NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Many-to-many role permissions mapping
CREATE TABLE role_permissions (
    role_id       VARCHAR(32) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id VARCHAR(64) NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, permission_id)
);

-- Many-to-many assignment of admin users to roles
CREATE TABLE admin_user_roles (
    admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE RESTRICT,
    role_id       VARCHAR(32) NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    assigned_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_by   UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    PRIMARY KEY (admin_user_id, role_id)
);

CREATE INDEX idx_admin_user_roles_user ON admin_user_roles(admin_user_id);
```

---

## Zero-Downtime Migration & Cutover Plan

We execute the transition using a 3-phase forward-compatible deployment:

### Phase 1: Dual-Write & Baseline Seeding (Expand Phase)
1. **Migration 1:**
   * Create `permissions`, `roles`, `role_permissions`, and `admin_user_roles`.
   * Seed standard roles (`superadmin`, `ops`, `support`, `read_only`) and their corresponding permissions.
   * **Backfill:** Populate `admin_user_roles` from existing `admin_users.role`:
     ```sql
     INSERT INTO admin_user_roles (admin_user_id, role_id)
     SELECT id, role FROM admin_users
     ON CONFLICT DO NOTHING;
     ```
2. **Trigger / Dual-Write Synchronization:**
   * Install a temporary trigger on `admin_users` to keep `admin_user_roles` synchronized whenever an admin row is created or modified by older instances:
     ```sql
     CREATE OR REPLACE FUNCTION sync_admin_user_role() RETURNS trigger AS $$
     BEGIN
         IF TG_OP = 'INSERT' THEN
             INSERT INTO admin_user_roles (admin_user_id, role_id) VALUES (NEW.id, NEW.role) ON CONFLICT DO NOTHING;
         ELSIF TG_OP = 'UPDATE' AND OLD.role IS DISTINCT FROM NEW.role THEN
             DELETE FROM admin_user_roles WHERE admin_user_id = NEW.id;
             INSERT INTO admin_user_roles (admin_user_id, role_id) VALUES (NEW.id, NEW.role);
         END IF;
         RETURN NEW;
     END;
     $$ LANGUAGE plpgsql;
     ```

### Phase 2: Application Cutover (Switch Phase)
1. Update `AdminIdentity` to carry effective permissions (`Permissions []string` alongside primary roles).
2. Update session lookup queries (`AdminSessionLookup`) to join against `admin_user_roles` and `role_permissions`.
3. Switch route-level guards from role checking (`RequireAdminRole`) to capability/permission checking (`RequirePermission("chain:halt")`).
4. Update admin creation/mutation transactions to manage `admin_user_roles` with audit logging (`action = 'staff.role_assigned'`).
5. Deploy application instances. Both old and new instances function concurrently without conflicts.

### Phase 3: Cleanup (Contract Phase)
1. Remove synchronization trigger `sync_admin_user_role`.
2. Drop the obsolete `role` column constraint and column:
   ```sql
   ALTER TABLE admin_users DROP COLUMN role;
   ```
3. Full RBAC is now active with zero downtime.

---

## Preservation of Invariants & Audit Integrity
* **Audit Trail Survivability (FR-AUD-1/2):**
  * `admin_audit_log` references `admin_user_id REFERENCES admin_users(id) ON DELETE RESTRICT`. Since `admin_users.id` is immutable and untouched, all historical audit entries remain completely intact and attributable.
* **Deactivate-Not-Delete (T18):**
  * `admin_users.active` remains the master kill-switch. When `active = false`, session resolution immediately invalidates access regardless of assigned roles or permissions.
  * Role assignment changes are recorded as discrete audit rows (`admin_audit_log`) including previous and newly assigned roles.
