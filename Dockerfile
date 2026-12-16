FROM golang:1.26.12-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/jobira-api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/jobira-migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/booking-reminders ./cmd/booking-reminders \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/verification-reminders ./cmd/verification-reminders

FROM debian:bookworm-slim AS runtime

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 jobira \
    && useradd --system --uid 10001 --gid 10001 --no-create-home jobira

WORKDIR /app

COPY --from=builder /out/ /app/bin/
COPY --from=builder /src/migrations/ /app/migrations/

ENV APP_ENV=production
ENV PORT=8080

USER 10001:10001

EXPOSE 8080

CMD ["/app/bin/jobira-api"]
