#!/bin/sh
set -eu

permission="$(psql -X -v ON_ERROR_STOP=1 -qAt \
    -U "$POSTGRES_USER" \
    -d "$POSTGRES_DB" \
    -c "SELECT has_column_privilege('mapup_app', 'public.vehicles', 'status', 'UPDATE')")"

if [ "$permission" = "f" ]; then
    echo "Applying missing vehicle-status permission migration..."
    psql -X -v ON_ERROR_STOP=1 \
        -U "$POSTGRES_USER" \
        -d "$POSTGRES_DB" \
        -f /migrations/005_vehicle_status_permission.sql
elif [ "$permission" != "t" ]; then
    echo "Unexpected result while checking vehicle-status permission." >&2
    exit 1
fi
