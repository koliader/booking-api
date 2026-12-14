# booking-api

Backend for the salon's online booking: the public catalogue, free slots and
bookings, and an admin API for the salon behind a JWT. Go, Gin, PostgreSQL.

The API is described in [openapi.yaml](openapi.yaml). A test keeps it in step
with the router.

## What it guarantees

- **No double booking.** The database refuses overlapping bookings for one
  master: an `EXCLUDE USING gist` constraint over `tstzrange(starts_at,
  ends_at)`, cancelled bookings aside. Two clients racing for the same slot
  get one 201 and one 409, whatever happens in the application.
- **Slots and bookings agree.** `GET /slots` and `POST /bookings` apply the
  same rules: a 30-minute grid, the future only, the whole visit within
  opening hours (in the salon's time zone, DST included), a master who
  performs the service and is free.
- **Clients' details stay private.** Public responses carry no names or
  phone numbers; only the admin routes do.
- **A change is announced, or it did not happen.** With the webhook on, every
  booking made, confirmed, cancelled or moved stores its event in the same
  transaction, delivered afterwards, at least once. A receiver that is down does
  not slow or break the API. See [Webhook](#webhook).
- **Abuse is bounded.** `POST /bookings` and `POST /auth/login` allow 5
  requests a minute per client IP, then answer 429 with `Retry-After`.

## Layout

The architecture follows tellmi; the repository pattern follows backend-lab.

```
cmd/main.go                  config.Load, then app.Run
cmd/hash-password            prints the argon2id hash of the admin password
internal/config              viper; every field required unless tagged optional
internal/app                 wiring: pool, repositories, services, server
internal/domain              the types the services work with
internal/service/<name>      business rules; each declares the narrow
                             Repository interface it needs
internal/store/db            Postgres repositories over sqlc; they own their
                             transactions and turn pg errors into apperr codes
internal/store/db/migration  golang-migrate migrations (schema, demo seed)
internal/transport/api       Gin: handlers, middleware, error mapping
internal/transport/webhook   the events of a booking, their signed delivery
internal/token               JWT (HS256) maker and verifier
internal/apperr              error codes shared by the layers
```

Services are tested on in-memory fakes of their repositories; the
repositories and the webhook dispatcher, against a real Postgres.

## Run locally

Requires Go 1.26 and Docker.

```bash
make run        # app.env from the example, Postgres, migrations, go run
```

Or everything in containers (Postgres, migrations, then the API):

```bash
make up         # http://127.0.0.1:8090
make down
```

```bash
curl -s localhost:8090/services
curl -s "localhost:8090/slots?service_id=<id>&date=2026-12-11"
```

The dev admin is `admin` with the password noted in `app.env.example`:

```bash
TOKEN=$(curl -s -H 'Content-Type: application/json' \
  -d '{"login":"admin","password":"dev-only-admin-password"}' \
  localhost:8090/auth/login | jq -r .access_token)
curl -s -H "Authorization: Bearer $TOKEN" "localhost:8090/bookings?date=2026-12-11"
```

Confirm, cancel or move a booking. Moving keeps the length of the visit and,
without `master_id`, the master:

```bash
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"status":"confirmed"}' localhost:8090/bookings/<id>/status
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"starts_at":"2026-12-11T15:30:00+02:00"}' localhost:8090/bookings/<id>/time
```

## Tests and checks

```bash
make test-db    # once: creates and migrates the booking_test database
make test       # unit, handler and repository tests, with -race
make lint
```

Repository tests are skipped when `TEST_DB_SOURCE` is empty; `make test` sets it.

## Configuration

`app.env` locally; the environment in a container (`ENVIRONMENT=docker` or
`production`). Startup fails if a required value is missing.

| Variable | |
|---|---|
| `DB_SOURCE` | Postgres URL |
| `SERVER_ADDRESS` | listen address, e.g. `0.0.0.0:8080` |
| `ENVIRONMENT` | `dev`, `docker` or `production` |
| `SALON_TIMEZONE`, `OPENS_AT`, `CLOSES_AT` | opening hours, e.g. `Europe/Sofia`, `09:00`, `19:00` |
| `TOKEN_KEY` | JWT signing key, at least 32 characters (`openssl rand -base64 48`) |
| `ACCESS_TOKEN_DURATION` | e.g. `12h` |
| `ADMIN_LOGIN`, `ADMIN_PASSWORD_HASH` | the admin; the hash from `go run ./cmd/hash-password` |
| `CORS_ORIGINS` | optional; browser origins allowed to call the API, comma-separated |
| `TRUSTED_PROXIES` | optional; reverse proxies whose `X-Forwarded-For` is trusted |
| `WEBHOOK_URL` | optional; where bookings and their changes are announced, an absolute http(s) URL |
| `WEBHOOK_SECRET` | the signing key, at least 32 characters (`openssl rand -hex 32`); set it together with `WEBHOOK_URL`, or neither |

In deployment, set your own `TOKEN_KEY` and admin password: the ones in
`app.env.example` are public. Behind a reverse proxy, set `TRUSTED_PROXIES`,
or every client shares the proxy's rate limit.

## Logs

JSON lines on stderr, readable text with `ENVIRONMENT=dev`: the start and stop,
every request with its status and the reason of a failure, and what changed
(bookings, services, masters, admin sign-ins, webhook deliveries). 4xx are
`warn`, 5xx are `error`; successful `/health` probes are left out.

Names, phone numbers, comments, passwords and tokens are not logged. The client's
IP is, but only when it hits the rate limit.

## Webhook

With `WEBHOOK_URL` and `WEBHOOK_SECRET` set, every new booking and every
change of one is sent there:

```http
POST /webhook/bookings HTTP/1.1
Content-Type: application/json
X-Webhook-Id: 5f0c7c1e-9d0a-4f0e-8a57-1f1f5c0a9b11
X-Webhook-Timestamp: 1796889601
X-Webhook-Signature: <hex HMAC-SHA256 of "<timestamp>.<raw body>">

{
  "id": "5f0c7c1e-9d0a-4f0e-8a57-1f1f5c0a9b11",
  "type": "booking.created",
  "occurred_at": "2026-12-10T08:00:00.123456Z",
  "data": {
    "booking_id": "0b0f3a52-52a5-4a0e-b0ad-7a1f3c1c2d33",
    "client_name": "Ивана Примерова",
    "phone": "+359 88 000 0001",
    "comment": "",
    "service": "Дамско подстригване",
    "master": "Мария",
    "starts_at": "2026-12-11T08:00:00Z",
    "ends_at": "2026-12-11T08:45:00Z",
    "timezone": "Europe/Sofia",
    "status": "new",
    "version": 1
  }
}
```

The body is shown indented; it is sent compact, and the signature covers the
bytes as sent.

| Event | When | Also in `data` |
|---|---|---|
| `booking.created` | a client booked | |
| `booking.confirmed` | the status became `confirmed` | |
| `booking.cancelled` | the status became `cancelled` | |
| `booking.reopened` | the status went back to `new` | `previous.status` |
| `booking.rescheduled` | the time or the master changed | `previous.starts_at`, `previous.ends_at`, `previous.master` |

`data` is always the whole booking after the change, so a receiver can act on an
event without having seen the ones before it. `occurred_at` is the time of the
change. A request that changes nothing, such as cancelling twice, sends nothing.

**Use `version`, not the order of arrival.** It is 1 for a new booking and grows
by one with each change. A `booking.created` that had to be retried can arrive
after the `booking.cancelled` that followed it; a receiver that remembers the
highest version it has applied knows to ignore the older event. Events recorded
before `version` existed have none: they are all `booking.created`, version 1.

What a receiver should do:

- compute the signature over the raw body, before parsing it, and compare in
  constant time;
- refuse a timestamp more than a few minutes old. Each attempt is signed anew,
  so an honest retry always has a fresh one;
- remember `X-Webhook-Id` and ignore repeats. The id and the body are the same
  on every attempt. Delivery is at least once: an answer lost on the way back
  means the event comes again;
- answer 2xx within 30 seconds, once the event is safely handled.

Anything but a 2xx is a failure, redirects included (they are not followed).
Failed events are retried after 10 seconds, then twice as long each time, up to
30 minutes, with jitter. After 200 attempts, about 3 days, the event becomes
`failed`: an error is logged and the row stays in the `outbox` table. The admin
can see what is stuck and, once the receiver works, send failed events again:

```bash
curl -s -H "Authorization: Bearer $TOKEN" localhost:8090/webhook/status
# {"enabled":true,"pending":0,"failed":2,"oldest_pending_at":null}
curl -s -X POST -H "Authorization: Bearer $TOKEN" localhost:8090/webhook/retry
# {"requeued":2}
```

The reason of each failure is in the log and in `outbox.last_error`.

Events go out one at a time per instance. Several instances share the work: a
claimed event is leased for a minute, so two do not send it at once, and one
left by a crashed instance is picked up by another. Order is not guaranteed, see
`version` above.

Events carry names and phone numbers. Delivered ones are deleted after 7 days;
failed ones wait for a person, so check on them. Logs carry only event ids and
the reason of a failure. Turning the webhook off stops recording and sending
(versions still grow); events still pending stay until it is turned on again.

## Image

```bash
docker build -t booking-api .
```

The image holds the API, the `migrate` binary and the migrations. Run the
migrations as a one-shot container before the API:

```bash
docker run --rm booking-api migrate -path /app/migration -database "$DB_SOURCE" up
```
