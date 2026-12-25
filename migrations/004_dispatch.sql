ALTER TABLE orders
    ADD COLUMN dispatch_round integer NOT NULL DEFAULT 1 CHECK (dispatch_round > 0),
    ADD COLUMN dispatch_backoff integer NOT NULL DEFAULT 0 CHECK (dispatch_backoff BETWEEN 0 AND 4),
    ADD COLUMN dispatch_after timestamptz;
CREATE INDEX orders_waiting ON orders (dispatch_after, updated_at)
    WHERE status='READY' AND rider_id IS NULL;

CREATE TABLE dispatch_offers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id uuid NOT NULL REFERENCES orders(id),
    rider_id uuid NOT NULL REFERENCES riders(id),
    status text NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','ACCEPTED','EXPIRED','CANCELLED','REJECTED')),
    search_round integer NOT NULL CHECK (search_round > 0),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    accepted_at timestamptz,
    CHECK ((status='ACCEPTED') = (accepted_at IS NOT NULL)),
    CHECK (accepted_at >= created_at AND accepted_at < expires_at),
    UNIQUE (order_id,id,rider_id)
);
CREATE UNIQUE INDEX one_pending_offer ON dispatch_offers(order_id) WHERE status='PENDING';
CREATE INDEX rider_inbox ON dispatch_offers(rider_id,expires_at) WHERE status='PENDING';
CREATE INDEX offer_deadlines ON dispatch_offers(expires_at) WHERE status='PENDING';
CREATE INDEX previous_candidates ON dispatch_offers(order_id,search_round,rider_id)
    WHERE status IN ('EXPIRED','REJECTED');

-- No reassignment after acceptance in this lifecycle. Keep the closed row for history.
CREATE TABLE assignments (
    order_id uuid PRIMARY KEY REFERENCES orders(id),
    rider_id uuid NOT NULL REFERENCES riders(id),
    offer_id uuid NOT NULL UNIQUE,
    status text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','CANCELLED','DELIVERED')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    closed_at timestamptz,
    CHECK ((status='ACTIVE') = (closed_at IS NULL)),
    FOREIGN KEY (order_id,offer_id,rider_id) REFERENCES dispatch_offers(order_id,id,rider_id),
    UNIQUE (order_id,rider_id)
);
CREATE INDEX rider_active ON assignments(rider_id) WHERE status='ACTIVE';
ALTER TABLE orders ADD FOREIGN KEY (id,rider_id) REFERENCES assignments(order_id,rider_id);

-- Dispatch events describe a READY order without advancing its food status.
ALTER TABLE order_events
    ADD COLUMN event_type text NOT NULL DEFAULT 'STATUS',
    ADD COLUMN offer_id uuid REFERENCES dispatch_offers(id),
    ALTER COLUMN actor_id DROP NOT NULL,
    DROP CONSTRAINT order_events_check1,
    ADD CHECK (
        (event_type='STATUS' AND previous_status IS DISTINCT FROM new_status
            AND actor_id IS NOT NULL AND offer_id IS NULL)
        OR (event_type IN ('OFFER_EXPIRED','OFFER_ACCEPTED') AND previous_status='READY'
            AND new_status='READY' AND offer_id IS NOT NULL
            AND (actor_id IS NULL) = (event_type='OFFER_EXPIRED'))
    );
CREATE UNIQUE INDEX offer_event ON order_events(offer_id,event_type) WHERE offer_id IS NOT NULL;
