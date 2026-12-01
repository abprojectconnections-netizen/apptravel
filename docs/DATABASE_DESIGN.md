# Database Design

Authoritative logical ERD: `docs/database/erd.md`.

Selected migrations:

- `0001` initial travel entities and MVP additions
- `0002` DEV seed data
- `0003` booking trip details
- `0004` persistence and engagement additions
- `0005` partner/admin/staff portals · `0006` demo catalog seed · `0007` platform settings
- `0008` `payment_intents.provider_ref` (Stripe `pi_…`, unique, NULL for mock/wallet/legacy rows) and index `(status, created_at)` for PSP reconciliation. Additive; `down` drops the column (stored Stripe ids are lost, rows are kept). Verified on MySQL 8.0.46: up → down → up with existing rows (row count and amounts unchanged), unique index rejects a duplicate Stripe id, reconciliation query uses `ix_pi_status_created` (range).

Critical rules include numeric booking IDs, opaque async/payment IDs, decimal monetary values, UTC timestamps, refresh-token hash storage, and transactional booking/wallet operations.

Migration and seed verification must be repeated against MySQL 8 before Phase completion.
