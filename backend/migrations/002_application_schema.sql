CREATE TABLE geofences (
    id TEXT PRIMARY KEY DEFAULT ('geo_' || gen_random_uuid()::TEXT),
    name TEXT NOT NULL,
    description TEXT,
    category TEXT NOT NULL CHECK (
        category IN ('delivery_zone', 'restricted_zone', 'toll_zone', 'customer_area')
    ),
    polygon geometry(Polygon, 4326) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    CONSTRAINT geofences_polygon_valid CHECK (ST_IsValid(polygon) AND NOT ST_IsEmpty(polygon))
);

COMMENT ON COLUMN geofences.polygon IS
    'SRID 4326 polygon. API coordinate pairs are [latitude, longitude]; convert each pair to ST_MakePoint(longitude, latitude) before constructing the geometry.';

CREATE TABLE vehicles (
    id TEXT PRIMARY KEY DEFAULT ('veh_' || gen_random_uuid()::TEXT),
    vehicle_number TEXT NOT NULL UNIQUE,
    driver_name TEXT NOT NULL,
    vehicle_type TEXT NOT NULL,
    phone TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE vehicle_locations (
    id TEXT PRIMARY KEY DEFAULT ('loc_' || gen_random_uuid()::TEXT),
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id) ON DELETE RESTRICT,
    latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    "timestamp" TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE vehicle_geofence_states (
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    geofence_id TEXT NOT NULL REFERENCES geofences(id) ON DELETE CASCADE,
    is_inside BOOLEAN NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (vehicle_id, geofence_id)
);

CREATE TABLE alert_rules (
    id TEXT PRIMARY KEY DEFAULT ('rule_' || gen_random_uuid()::TEXT),
    geofence_id TEXT NOT NULL REFERENCES geofences(id) ON DELETE RESTRICT,
    vehicle_id TEXT REFERENCES vehicles(id) ON DELETE RESTRICT,
    event_type TEXT NOT NULL CHECK (event_type IN ('entry', 'exit', 'both')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE violations (
    id TEXT PRIMARY KEY DEFAULT ('viol_' || gen_random_uuid()::TEXT),
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id) ON DELETE RESTRICT,
    geofence_id TEXT NOT NULL REFERENCES geofences(id) ON DELETE RESTRICT,
    event_type TEXT NOT NULL CHECK (event_type IN ('entry', 'exit')),
    latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    "timestamp" TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE alerts (
    id TEXT PRIMARY KEY DEFAULT ('alert_' || gen_random_uuid()::TEXT),
    alert_rule_id TEXT NOT NULL REFERENCES alert_rules(id) ON DELETE RESTRICT,
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id) ON DELETE RESTRICT,
    geofence_id TEXT NOT NULL REFERENCES geofences(id) ON DELETE RESTRICT,
    event_type TEXT NOT NULL CHECK (event_type IN ('entry', 'exit')),
    payload_json JSONB NOT NULL,
    delivered_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX geofences_polygon_gist_idx ON geofences USING GIST (polygon);
CREATE INDEX geofences_category_idx ON geofences (category);

CREATE INDEX vehicle_locations_vehicle_timestamp_idx
    ON vehicle_locations (vehicle_id, "timestamp" DESC);
CREATE INDEX vehicle_geofence_states_geofence_idx
    ON vehicle_geofence_states (geofence_id);

CREATE UNIQUE INDEX alert_rules_all_vehicles_unique_idx
    ON alert_rules (geofence_id, event_type)
    WHERE vehicle_id IS NULL;
CREATE UNIQUE INDEX alert_rules_specific_vehicle_unique_idx
    ON alert_rules (geofence_id, vehicle_id, event_type)
    WHERE vehicle_id IS NOT NULL;
CREATE INDEX alert_rules_vehicle_idx ON alert_rules (vehicle_id);

CREATE INDEX violations_vehicle_timestamp_idx
    ON violations (vehicle_id, "timestamp" DESC);
CREATE INDEX violations_geofence_timestamp_idx
    ON violations (geofence_id, "timestamp" DESC);

CREATE INDEX alerts_alert_rule_idx ON alerts (alert_rule_id);
CREATE INDEX alerts_vehicle_created_idx ON alerts (vehicle_id, created_at DESC);
CREATE INDEX alerts_geofence_created_idx ON alerts (geofence_id, created_at DESC);
