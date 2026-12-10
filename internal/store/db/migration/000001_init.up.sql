-- btree_gist lets the bookings exclusion constraint compare master_id (=)
-- and the time range (&&) in one GiST index.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE services (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name         text        NOT NULL,
    duration_min integer     NOT NULL,
    price_cents  integer     NOT NULL,
    -- "from 31 €": the price depends on the work and is settled in the salon.
    price_from   boolean     NOT NULL DEFAULT false,
    -- An inactive service stays for its past bookings but cannot be booked.
    active       boolean     NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT services_name_key UNIQUE (name),
    CONSTRAINT services_name_length_check CHECK (char_length(name) BETWEEN 2 AND 100),
    CONSTRAINT services_duration_check CHECK (duration_min > 0 AND duration_min <= 480),
    CONSTRAINT services_price_check CHECK (price_cents >= 0)
);

CREATE TABLE masters (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL,
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT masters_name_length_check CHECK (char_length(name) BETWEEN 2 AND 100)
);

-- Which services a master performs.
CREATE TABLE master_services (
    master_id  uuid NOT NULL REFERENCES masters (id) ON DELETE CASCADE,
    service_id uuid NOT NULL REFERENCES services (id) ON DELETE CASCADE,
    PRIMARY KEY (master_id, service_id)
);

CREATE INDEX master_services_service_id_idx ON master_services (service_id);

CREATE TABLE bookings (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id  uuid        NOT NULL REFERENCES services (id),
    master_id   uuid        NOT NULL REFERENCES masters (id),
    client_name text        NOT NULL,
    phone       text        NOT NULL,
    comment     text        NOT NULL DEFAULT '',
    starts_at   timestamptz NOT NULL,
    ends_at     timestamptz NOT NULL,
    status      text        NOT NULL DEFAULT 'new',
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT bookings_client_name_length_check CHECK (char_length(client_name) BETWEEN 2 AND 100),
    CONSTRAINT bookings_phone_length_check CHECK (char_length(phone) BETWEEN 6 AND 20),
    CONSTRAINT bookings_comment_length_check CHECK (char_length(comment) <= 500),
    CONSTRAINT bookings_time_check CHECK (ends_at > starts_at),
    CONSTRAINT bookings_status_check CHECK (status IN ('new', 'confirmed', 'cancelled')),
    -- The guarantee against double booking: no two live bookings of one master
    -- overlap. Holds under concurrent requests, which a check in Go cannot.
    CONSTRAINT bookings_no_overlap EXCLUDE USING gist (
        master_id WITH =,
        tstzrange(starts_at, ends_at) WITH &&
    ) WHERE (status <> 'cancelled')
);

CREATE INDEX bookings_starts_at_idx ON bookings (starts_at);
