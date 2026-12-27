-- NULL keeps existing accounts and evaluator traffic in the original pool.
-- A non-null workspace is either an opt-in practice pool or one private tour.
ALTER TABLE users ADD COLUMN workspace uuid;
CREATE INDEX practice_users ON users(workspace, role) WHERE workspace IS NOT NULL;
ALTER TABLE orders ADD COLUMN items jsonb NOT NULL DEFAULT '[]',
 ADD COLUMN tour_until timestamptz;
CREATE UNIQUE INDEX one_guided_order ON orders(customer_id) WHERE tour_until IS NOT NULL;
CREATE INDEX recent_orders ON orders(created_at DESC,id);
CREATE INDEX recent_activity ON order_events(created_at DESC);
