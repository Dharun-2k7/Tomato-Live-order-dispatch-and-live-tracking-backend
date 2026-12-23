CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    role text NOT NULL CHECK (role IN ('customer','restaurant','rider','admin')),
    email text UNIQUE CHECK (email = lower(btrim(email)) AND length(email) BETWEEN 3 AND 254),
    password_hash text CHECK (length(password_hash) = 60),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, role),
    -- Evaluation identities have no password login.
    CHECK ((email IS NULL) = (password_hash IS NULL)),
    CHECK (role <> 'admin' OR password_hash IS NOT NULL)
);

CREATE TABLE restaurants (
    id uuid PRIMARY KEY,
    role text NOT NULL DEFAULT 'restaurant' CHECK (role = 'restaurant'),
    pickup geography(Point,4326) NOT NULL CHECK (NOT ST_IsEmpty(pickup::geometry)),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (id, role) REFERENCES users(id, role)
);
CREATE INDEX restaurants_pickup_geo ON restaurants USING gist(pickup);

CREATE TABLE riders (
    id uuid PRIMARY KEY,
    role text NOT NULL DEFAULT 'rider' CHECK (role = 'rider'),
    capacity integer NOT NULL DEFAULT 2 CHECK (capacity > 0),
    reserved_slots integer NOT NULL DEFAULT 0 CHECK (reserved_slots >= 0),
    active_deliveries integer NOT NULL DEFAULT 0 CHECK (active_deliveries >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (reserved_slots + active_deliveries <= capacity),
    FOREIGN KEY (id, role) REFERENCES users(id, role)
);

-- Only evaluation seeding uses this table until the location ingestion phase.
CREATE TABLE rider_locations (
    rider_id uuid PRIMARY KEY REFERENCES riders(id),
    position geography(Point,4326) NOT NULL CHECK (NOT ST_IsEmpty(position::geometry)),
    last_seen_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX rider_locations_geo ON rider_locations USING gist(position);
