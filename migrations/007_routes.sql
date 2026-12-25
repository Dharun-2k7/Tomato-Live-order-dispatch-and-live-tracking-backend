ALTER TABLE assignments ADD COLUMN batch_rejected boolean NOT NULL DEFAULT false;
CREATE TABLE delivery_routes (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 rider_id uuid NOT NULL,
 first_order uuid NOT NULL,
 second_order uuid NOT NULL CHECK(second_order<>first_order),
 FOREIGN KEY(first_order,rider_id) REFERENCES assignments(order_id,rider_id),
 FOREIGN KEY(second_order,rider_id) REFERENCES assignments(order_id,rider_id),
 version integer NOT NULL DEFAULT 1,
 detour_seconds integer NOT NULL CHECK(detour_seconds>=0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 closed_at timestamptz
);
CREATE UNIQUE INDEX active_route ON delivery_routes(rider_id) WHERE closed_at IS NULL;
CREATE TABLE delivery_route_stops (
 route_id uuid NOT NULL REFERENCES delivery_routes(id),
 seq integer NOT NULL CHECK(seq BETWEEN 1 AND 4),
 order_id uuid NOT NULL REFERENCES assignments(order_id),
 kind text NOT NULL CHECK(kind IN ('PICKED_UP','DELIVERED')),
 position geography(Point,4326) NOT NULL,
 completed_at timestamptz,
 cancelled_at timestamptz,
 CHECK(completed_at IS NULL OR cancelled_at IS NULL),
 PRIMARY KEY(route_id,seq),
 UNIQUE(order_id,kind)
);
CREATE FUNCTION notify_route() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_notify('tomato_tracking','order:'||NEW.first_order);
 PERFORM pg_notify('tomato_tracking','order:'||NEW.second_order);
 RETURN NEW;
END;
$$;
CREATE TRIGGER route_change AFTER INSERT OR UPDATE ON delivery_routes
 FOR EACH ROW EXECUTE FUNCTION notify_route();
