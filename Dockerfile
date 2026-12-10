# The API image. It also carries the migrate binary and the migrations, so the
# same image runs them as a one-shot container before the API starts:
#
#   docker build -t booking-api .
#   docker run --rm -e DB_SOURCE=... booking-api migrate -path /app/migration -database "$DB_SOURCE" up

ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=alpine:3.21

FROM ${GO_IMAGE} AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# Pinned like the Makefile's MIGRATE.
RUN CGO_ENABLED=0 go install -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/booking-api ./cmd

FROM ${RUNTIME_IMAGE}
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=builder /go/bin/migrate /usr/local/bin/migrate
COPY --from=builder /out/booking-api ./booking-api
COPY internal/store/db/migration ./migration
USER appuser
ENV ENVIRONMENT=docker
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
  CMD wget -qO /dev/null http://127.0.0.1:8080/health || exit 1
CMD ["/app/booking-api"]
