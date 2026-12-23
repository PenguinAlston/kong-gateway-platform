-- Allow explicit reconcile Deployments. Additive: existing publish/rollback rows stay valid.

ALTER TABLE deployments DROP CONSTRAINT IF EXISTS deployments_action_check;
ALTER TABLE deployments ADD CONSTRAINT deployments_action_check CHECK (action IN ('publish', 'rollback', 'reconcile'));
