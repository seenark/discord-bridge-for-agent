# syntax=docker/dockerfile:1
# One image: web build (bun) -> Go build with the SPA embedded -> distroless.

FROM --platform=$BUILDPLATFORM oven/bun:1 AS web
WORKDIR /src
COPY . .
RUN bun install --frozen-lockfile && bun run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS server
WORKDIR /src/apps/server
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server ./
COPY --from=web /src/apps/web/dist/ ./internal/webui/dist/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/relay ./cmd/relay \
 && mkdir /out/data && chown 65532:65532 /out/data

FROM --platform=linux/amd64 gcr.io/distroless/static-debian12:nonroot
COPY --from=server /out/relay /relay
# Named volumes inherit this directory's ownership (uid 65532, non-root).
COPY --from=server --chown=65532:65532 /out/data /data
ENV DATA_DIR=/data PORT=8080
VOLUME /data
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/relay"]
