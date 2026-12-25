-- Only unassigned, paid READY orders can contribute to demand.
CREATE INDEX waiting_by_restaurant ON orders(restaurant_id,updated_at)
 WHERE status='READY' AND payment_status='PAID' AND rider_id IS NULL;
ALTER TABLE orders ADD COLUMN surge_retries integer NOT NULL DEFAULT 0 CHECK (surge_retries >= 0);
