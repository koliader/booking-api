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
internal/token               JWT (HS256) maker and verifier
internal/apperr              error codes shared by the layers
```

Services are tested on in-memory fakes of their repositories; the
repositories, against a real Postgres.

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

In deployment, set your own `TOKEN_KEY` and admin password: the ones in
`app.env.example` are public. Behind a reverse proxy, set `TRUSTED_PROXIES`,
or every client shares the proxy's rate limit.

## Image

```bash
docker build -t booking-api .
```

The image holds the API, the `migrate` binary and the migrations. Run the
migrations as a one-shot container before the API:

```bash
docker run --rm booking-api migrate -path /app/migration -database "$DB_SOURCE" up
```
