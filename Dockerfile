FROM golang:1.26.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=development
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /build/api ./cmd && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /build/bootstrap ./cmd/bootstrap

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && \
    rm -rf /var/lib/apt/lists/* && \
    groupadd --gid 10001 lms && useradd --uid 10001 --gid 10001 --no-create-home lms && \
    mkdir -p /app /var/lib/lms/media /var/log/lms && chown -R 10001:10001 /var/lib/lms /var/log/lms
WORKDIR /app
COPY --from=build /build/api /build/bootstrap /app/
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=4s --start-period=15s --retries=5 CMD curl --fail --silent http://127.0.0.1:8080/api/v1/readyz >/dev/null || exit 1
ENTRYPOINT ["/app/api"]
