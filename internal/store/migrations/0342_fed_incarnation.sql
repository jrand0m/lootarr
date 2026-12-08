-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- The incarnation of this node's federation store, drawn at its first
-- enable: the origin of its changes is "<node>~<incarnation>", so a node
-- that loses its database comes back with new streams instead of reusing
-- the dots of its earlier ones. A store enabled before keeps '' and writes
-- under the bare node id.
ALTER TABLE fed_node ADD COLUMN incarnation TEXT NOT NULL DEFAULT '';
