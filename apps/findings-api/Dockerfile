# syntax=docker/dockerfile:1.7
# ---------- build stage ----------
FROM golang:1.26-alpine AS build
WORKDIR /src

# Cache module layer.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

# Build static binary.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags='-s -w' -o /out/findings-api ./cmd/api

# ---------- runtime stage ----------
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/findings-api /app/findings-api
COPY --from=build /src/docs/openapi.yml /app/docs/openapi.yml
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/findings-api"]
