# 1) frontend build
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# 2) static Go binary, cross-compiled on the build host (no QEMU)
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ARG TARGETOS TARGETARCH
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/server ./cmd/server

# 3) runtime: no shell, runs as uid 65532
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/server /app/server
COPY --from=web /src/dist /app/dist
ENV STATIC_DIR=/app/dist
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/server"]
