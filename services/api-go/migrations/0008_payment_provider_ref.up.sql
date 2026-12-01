-- Store the PSP's own object id (Stripe PaymentIntent pi_...) so reconciliation can read it directly instead of
-- relying on the eventually-consistent Search API, and index the reconciliation scan.
-- Additive only: existing rows keep provider_ref = NULL (they fall back to search by metadata).
ALTER TABLE payment_intents
  ADD COLUMN provider_ref VARCHAR(64) NULL AFTER client_secret,
  ADD UNIQUE KEY ux_pi_provider_ref (provider_ref),
  ADD KEY ix_pi_status_created (status, created_at);
