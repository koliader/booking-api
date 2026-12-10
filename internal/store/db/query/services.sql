-- name: ListServices :many
SELECT * FROM services
WHERE NOT sqlc.arg(only_active)::bool OR active
ORDER BY name;

-- name: GetService :one
SELECT * FROM services
WHERE id = $1;

-- name: CreateService :one
INSERT INTO services (name, duration_min, price_cents, price_from)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateService :one
UPDATE services
SET name = $2, duration_min = $3, price_cents = $4, price_from = $5, active = $6
WHERE id = $1
RETURNING *;
