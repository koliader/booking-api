-- name: ListMasters :many
SELECT * FROM masters
WHERE NOT sqlc.arg(only_active)::bool OR active
ORDER BY name;

-- name: GetMaster :one
SELECT * FROM masters
WHERE id = $1;

-- name: CreateMaster :one
INSERT INTO masters (name)
VALUES ($1)
RETURNING *;

-- name: UpdateMaster :one
UPDATE masters
SET name = $2, active = $3
WHERE id = $1
RETURNING *;

-- name: ListMasterServices :many
SELECT * FROM master_services
ORDER BY master_id;

-- name: ListServiceIDsOfMaster :many
SELECT service_id FROM master_services
WHERE master_id = $1;

-- name: DeleteMasterServices :exec
DELETE FROM master_services
WHERE master_id = $1;

-- name: AddMasterService :exec
INSERT INTO master_services (master_id, service_id)
VALUES ($1, $2);

-- name: ListMastersForService :many
-- Active masters who perform an active service.
SELECT m.* FROM masters m
JOIN master_services ms ON ms.master_id = m.id
JOIN services s ON s.id = ms.service_id
WHERE ms.service_id = $1 AND m.active AND s.active
ORDER BY m.name;
