-- Counts the changes of a booking. Events carry it, because they may arrive in
-- any order: a receiver that has seen version 3 knows to ignore version 2.
ALTER TABLE bookings ADD COLUMN version integer NOT NULL DEFAULT 1;
