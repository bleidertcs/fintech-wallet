# syntax=docker/dockerfile:1.7

ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-alpine AS builder

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /src

# Copy shared pkg module first for better layer caching.
COPY pkg/go.mod pkg/go.sum ./pkg/
RUN --mount=type=cache,target=/go/pkg/mod \
    cd pkg && go mod download

ARG SERVICE
RUN test -n "${SERVICE}" || (echo "ERROR: --build-arg SERVICE=<service-name> is required" && exit 1)

COPY ${SERVICE}/go.mod ${SERVICE}/go.sum ./${SERVICE}/
RUN --mount=type=cache,target=/go/pkg/mod \
    cd ${SERVICE} && go mod download

COPY pkg/ ./pkg/
COPY ${SERVICE}/ ./${SERVICE}/

ARG APP_VERSION=1.1.1
ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd ${SERVICE} && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X main.version=${APP_VERSION}" \
    -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot AS runtime

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/server /server

USER nonroot:nonroot

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/server", "-healthcheck"]

ENTRYPOINT ["/server"]
