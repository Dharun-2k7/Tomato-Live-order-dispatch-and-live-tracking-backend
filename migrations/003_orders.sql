CREATE TYPE order_status AS ENUM (
    'PLACED', 'ACCEPTED', 'READY', 'PICKED_UP', 'DELIVERED', 'CANCELLED'
);

CREATE TABLE orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id uuid NOT NULL,
    customer_role text NOT NULL DEFAULT 'customer' CHECK (customer_role = 'customer'),
    restaurant_id uuid NOT NULL REFERENCES restaurants(id),
    rider_id uuid REFERENCES riders(id),
    delivery_location geography(Point,4326) NOT NULL CHECK (NOT ST_IsEmpty(delivery_location::geometry)),
    total bigint NOT NULL CHECK (total > 0),
    status order_status NOT NULL DEFAULT 'PLACED',
    payment_status text NOT NULL DEFAULT 'PENDING'
        CHECK (payment_status IN ('PENDING','PAID','REFUND_REQUIRED')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (customer_id,customer_role) REFERENCES users(id,role),
    CHECK (status IN ('PLACED','CANCELLED') OR payment_status = 'PAID'),
    CHECK (payment_status <> 'REFUND_REQUIRED' OR status = 'CANCELLED'),
    CHECK (status NOT IN ('PICKED_UP','DELIVERED') OR rider_id IS NOT NULL)
);
CREATE INDEX orders_customer ON orders(customer_id,created_at DESC);
CREATE INDEX orders_restaurant ON orders(restaurant_id,status);
CREATE INDEX orders_rider ON orders(rider_id,status) WHERE rider_id IS NOT NULL;

CREATE TABLE order_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id uuid NOT NULL REFERENCES orders(id),
    previous_status order_status,
    new_status order_status NOT NULL,
    actor_id uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK ((previous_status IS NULL) = (new_status = 'PLACED')),
    CHECK (previous_status IS DISTINCT FROM new_status)
);
CREATE INDEX order_events_history ON order_events(order_id,created_at);

CREATE FUNCTION protect_order_events() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'order history is append-only';
END;
$$;
CREATE TRIGGER immutable_history BEFORE UPDATE OR DELETE OR TRUNCATE ON order_events
    FOR EACH STATEMENT EXECUTE FUNCTION protect_order_events();

CREATE TABLE idempotency_keys (
    customer_id uuid NOT NULL REFERENCES users(id),
    endpoint text NOT NULL,
    request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    -- Claim the key before inserting the order. The order must exist by commit.
    order_id uuid NOT NULL UNIQUE REFERENCES orders(id) DEFERRABLE INITIALLY DEFERRED,
    response_body json NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(customer_id,endpoint,request_key)
);

-- Only successfully applied payment.succeeded events enter this table.
CREATE TABLE payment_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_event_id text NOT NULL UNIQUE CHECK (length(provider_event_id) BETWEEN 1 AND 255),
    order_id uuid NOT NULL UNIQUE REFERENCES orders(id),
    event_type text NOT NULL CHECK (event_type = 'payment.succeeded'),
    amount bigint NOT NULL CHECK (amount > 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
