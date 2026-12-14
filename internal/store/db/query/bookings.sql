-- name: LockMasters :exec
-- Taken before a booking gets a time, so that such changes of one master's day
-- go one after another. Without it two that overlap wait for each other inside
-- bookings_no_overlap, and one ends as a deadlock instead of a conflict. Ordered,
-- for a change that needs two masters. NO KEY: foreign keys are not held up.
SELECT id FROM masters
WHERE id = ANY(sqlc.arg(master_ids)::uuid[])
ORDER BY id
FOR NO KEY UPDATE;

-- name: CreateBooking :one
INSERT INTO bookings (service_id, master_id, client_name, phone, comment, starts_at, ends_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: GetBooking :one
SELECT b.*, s.name AS service_name, m.name AS master_name
FROM bookings b
JOIN services s ON s.id = b.service_id
JOIN masters m ON m.id = b.master_id
WHERE b.id = $1;

-- name: ListBookings :many
-- Bookings starting in [from, to), earliest first.
SELECT b.*, s.name AS service_name, m.name AS master_name
FROM bookings b
JOIN services s ON s.id = b.service_id
JOIN masters m ON m.id = b.master_id
WHERE b.starts_at >= sqlc.arg(from_time) AND b.starts_at < sqlc.arg(to_time)
ORDER BY b.starts_at, m.name;

-- name: LockBooking :one
-- Makes other changes of the booking wait until this transaction ends. Read the
-- booking with GetBooking afterwards, not here with a join: a statement that had
-- to wait sees the new row of bookings beside the old one of masters.
SELECT id FROM bookings
WHERE id = $1
FOR UPDATE;

-- name: UpdateBookingStatus :one
-- The clock, not now(): that is when the transaction began, before it waited for
-- an earlier change.
UPDATE bookings
SET status = $2, version = version + 1
WHERE id = $1
RETURNING clock_timestamp()::timestamptz AS changed_at;

-- name: RescheduleBooking :one
UPDATE bookings
SET master_id = $2, starts_at = $3, ends_at = $4, version = version + 1
WHERE id = $1
RETURNING clock_timestamp()::timestamptz AS changed_at;

-- name: ListBusyIntervals :many
-- Live bookings of the given masters that overlap [from, to).
SELECT id, master_id, starts_at, ends_at
FROM bookings
WHERE master_id = ANY(sqlc.arg(master_ids)::uuid[])
  AND status <> 'cancelled'
  AND tstzrange(starts_at, ends_at) && tstzrange(sqlc.arg(from_time)::timestamptz, sqlc.arg(to_time)::timestamptz)
ORDER BY master_id, starts_at;
