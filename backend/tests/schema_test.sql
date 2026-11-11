BEGIN;

DO $$
DECLARE
    foreign_key_count INTEGER;
    timestamp_column_count INTEGER;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'postgis') THEN
        RAISE EXCEPTION 'PostGIS extension is not enabled';
    END IF;

    IF (SELECT COUNT(*) FROM information_schema.tables
        WHERE table_schema = 'public'
          AND table_name IN (
              'geofences', 'vehicles', 'vehicle_locations',
              'vehicle_geofence_states', 'alert_rules', 'violations', 'alerts'
          )) <> 7 THEN
        RAISE EXCEPTION 'Expected all seven application tables';
    END IF;

    SELECT COUNT(*) INTO foreign_key_count
    FROM pg_constraint
    WHERE contype = 'f'
      AND conrelid IN (
          'vehicle_locations'::regclass,
          'vehicle_geofence_states'::regclass,
          'alert_rules'::regclass,
          'violations'::regclass,
          'alerts'::regclass
      );
    IF foreign_key_count <> 10 THEN
        RAISE EXCEPTION 'Expected 10 application foreign keys, got %', foreign_key_count;
    END IF;

    SELECT COUNT(*) INTO timestamp_column_count
    FROM information_schema.columns
    WHERE table_schema = 'public'
      AND table_name IN (
          'geofences', 'vehicles', 'vehicle_locations',
          'vehicle_geofence_states', 'alert_rules', 'violations', 'alerts'
      )
      AND column_name IN ('timestamp', 'created_at', 'updated_at', 'delivered_at')
      AND data_type = 'timestamp with time zone';
    IF timestamp_column_count <> 10 THEN
        RAISE EXCEPTION 'Expected 10 TIMESTAMPTZ columns, got %', timestamp_column_count;
    END IF;

    IF Find_SRID('public', 'geofences', 'polygon') <> 4326 THEN
        RAISE EXCEPTION 'Geofence polygon SRID must be 4326';
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_indexes
        WHERE schemaname = 'public'
          AND tablename = 'geofences'
          AND indexname = 'geofences_polygon_gist_idx'
          AND indexdef ILIKE '%USING gist%'
    ) THEN
        RAISE EXCEPTION 'Geofence GiST index is missing';
    END IF;
END
$$;

INSERT INTO geofences (id, name, category, polygon)
VALUES (
    'geo_schema_test',
    'Schema test polygon',
    'delivery_zone',
    ST_GeomFromText(
        'POLYGON((-122.42 37.77, -122.41 37.77, -122.41 37.78, -122.42 37.78, -122.42 37.77))',
        4326
    )
);

INSERT INTO vehicles (id, vehicle_number, driver_name, vehicle_type, phone)
VALUES ('veh_schema_test', 'SCHEMA-TEST-1', 'Schema Test', 'car', '0000000000');

INSERT INTO vehicle_locations (
    vehicle_id, latitude, longitude, "timestamp"
) VALUES (
    'veh_schema_test', 37.77, -122.42, NOW()
);

INSERT INTO violations (
    vehicle_id, geofence_id, event_type, latitude, longitude, "timestamp"
) VALUES (
    'veh_schema_test', 'geo_schema_test', 'entry', 37.77, -122.42, NOW()
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM geofences
        WHERE id = 'geo_schema_test'
          AND ST_SRID(polygon) = 4326
          AND ST_AsText(polygon) LIKE 'POLYGON((-122.42 37.77%'
    ) THEN
        RAISE EXCEPTION 'Sample polygon did not retain longitude/latitude ordering';
    END IF;

    BEGIN
        INSERT INTO geofences (name, category, polygon)
        VALUES (
            'Invalid category test',
            'unknown_zone',
            ST_GeomFromText('POLYGON((0 0, 1 0, 1 1, 0 1, 0 0))', 4326)
        );
        RAISE EXCEPTION 'Invalid geofence category was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO vehicles (vehicle_number, driver_name, vehicle_type, phone)
        VALUES ('SCHEMA-TEST-1', 'Duplicate Test', 'van', '0000000001');
        RAISE EXCEPTION 'Duplicate vehicle number was accepted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO alert_rules (geofence_id, event_type)
        VALUES ('geo_schema_test', 'invalid');
        RAISE EXCEPTION 'Invalid alert event type was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO violations (
            vehicle_id, geofence_id, event_type, latitude, longitude, "timestamp"
        ) VALUES (
            'veh_schema_test', 'geo_schema_test', 'both', 37.77, -122.42, NOW()
        );
        RAISE EXCEPTION 'Invalid violation event type was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO vehicle_geofence_states (vehicle_id, geofence_id, is_inside)
        VALUES ('veh_schema_test', 'geo_missing_test', TRUE);
        RAISE EXCEPTION 'Invalid vehicle/geofence reference was accepted';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;
END
$$;

INSERT INTO vehicle_geofence_states (vehicle_id, geofence_id, is_inside)
VALUES ('veh_schema_test', 'geo_schema_test', TRUE);

DO $$
BEGIN
    BEGIN
        INSERT INTO vehicle_geofence_states (vehicle_id, geofence_id, is_inside)
        VALUES ('veh_schema_test', 'geo_schema_test', FALSE);
        RAISE EXCEPTION 'Duplicate vehicle/geofence state was accepted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;
END
$$;

INSERT INTO alert_rules (id, geofence_id, event_type)
VALUES ('rule_schema_test', 'geo_schema_test', 'entry');
INSERT INTO alert_rules (geofence_id, event_type, vehicle_id)
VALUES ('geo_schema_test', 'exit', 'veh_schema_test');
INSERT INTO alerts (
    alert_rule_id, vehicle_id, geofence_id, event_type, payload_json
)
VALUES (
    'rule_schema_test', 'veh_schema_test', 'geo_schema_test', 'entry',
    '{"event_type":"entry"}'::JSONB
);

DO $$
BEGIN
    BEGIN
        INSERT INTO alert_rules (geofence_id, event_type)
        VALUES ('geo_schema_test', 'entry');
        RAISE EXCEPTION 'Duplicate all-vehicle alert rule was accepted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO alert_rules (geofence_id, event_type, vehicle_id)
        VALUES ('geo_schema_test', 'exit', 'veh_schema_test');
        RAISE EXCEPTION 'Duplicate vehicle-specific alert rule was accepted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;
END
$$;

SELECT 'Schema verification passed' AS result;

ROLLBACK;
