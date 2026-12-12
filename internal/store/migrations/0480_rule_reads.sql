-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0480: indexes for reading a rule's runs, a run's actions and recent actions.

CREATE INDEX rule_runs_rule ON rule_runs (rule_id, id);
CREATE INDEX rule_actions_run ON rule_actions (run_id, id);
CREATE INDEX rule_actions_created ON rule_actions (created_at);
