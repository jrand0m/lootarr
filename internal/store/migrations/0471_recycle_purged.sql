-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0471: a recycle action whose file the purge already deleted is closed as
-- purged, so only files still in the recycle area read as acted (writer:
-- the rule runner).

UPDATE rule_actions SET status = 'purged'
 WHERE rule_id IN ('upgradereplace', 'itemdelete') AND status = 'acted'
   AND json_extract(undo, '$.to') IN (
       SELECT candidate FROM rule_actions WHERE rule_id = 'recyclepurge' AND status = 'acted');
CREATE INDEX IF NOT EXISTS rule_actions_status ON rule_actions (rule_id, status, id);
