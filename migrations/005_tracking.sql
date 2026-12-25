-- PostgreSQL delivers these small hints only when the writer commits.
CREATE FUNCTION notify_tracking_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'orders' THEN
        PERFORM pg_notify('tomato_tracking', 'order:' || NEW.id::text);
    ELSE
        PERFORM pg_notify('tomato_tracking', 'rider:' || NEW.rider_id::text);
    END IF;
    RETURN NEW;
END;
$$;

-- Assignment, pickup, delivery and cancellation all update this order row.
CREATE TRIGGER tracking_order_change AFTER UPDATE OF status, rider_id ON orders
    FOR EACH ROW WHEN (OLD.status IS DISTINCT FROM NEW.status
                       OR OLD.rider_id IS DISTINCT FROM NEW.rider_id)
    EXECUTE FUNCTION notify_tracking_change();

-- A superseded ping that loses the UPSERT condition has no updated row.
CREATE TRIGGER tracking_location_change AFTER INSERT OR UPDATE ON rider_locations
    FOR EACH ROW EXECUTE FUNCTION notify_tracking_change();
