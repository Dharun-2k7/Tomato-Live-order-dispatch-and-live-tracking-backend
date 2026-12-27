WITH pickup AS (
    SELECT ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography AS point
)
SELECT l.rider_id, ST_Distance(l.position, pickup.point) AS distance_meters
FROM rider_locations l
JOIN riders r ON r.id = l.rider_id
JOIN users u ON u.id=r.id
CROSS JOIN pickup
WHERE l.last_seen_at > statement_timestamp() - interval '60 seconds'
  AND u.dispatch_pool IS NOT DISTINCT FROM $6::uuid
  AND r.reserved_slots + r.active_deliveries < r.capacity
  AND l.rider_id <> ALL(COALESCE($4::uuid[], '{}'::uuid[]))
  AND ST_DWithin(l.position, pickup.point, $3)
ORDER BY distance_meters, l.rider_id
LIMIT $5
