ALTER TABLE payment_intents
  DROP KEY ix_pi_status_created,
  DROP KEY ux_pi_provider_ref,
  DROP COLUMN provider_ref;
