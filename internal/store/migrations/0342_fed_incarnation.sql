-- The incarnation of this node's federation store, drawn at its first
-- enable: the origin of its changes is "<node>~<incarnation>", so a node
-- that loses its database comes back with new streams instead of reusing
-- the dots of its earlier ones. A store enabled before keeps '' and writes
-- under the bare node id.
ALTER TABLE fed_node ADD COLUMN incarnation TEXT NOT NULL DEFAULT '';
