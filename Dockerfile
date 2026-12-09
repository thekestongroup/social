# No BuildKit-only features (RUN --mount).

# ── 1. Build the app (Vue + Keston UI) ──────────────────────────────────────
FROM node:26-alpine AS build
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
# Node no longer ships corepack: install the pnpm package.json asks for.
RUN npm install --global "$(node -p 'require("./package.json").packageManager')"
RUN pnpm install --frozen-lockfile
COPY . .
# The footer shows the build: pass the commit with --build-arg GITHUB_SHA=<sha>.
ARG GITHUB_SHA=""
ENV GITHUB_SHA=$GITHUB_SHA
RUN pnpm build

# ── 2. The server (Go): serves the app, and its own API at /api ─────────────
FROM golang:1.27-alpine AS server
WORKDIR /src
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/cmd ./cmd
COPY api/internal ./internal
# nodynamic: WebP (internal/media) built in, not loaded from the system.
RUN CGO_ENABLED=0 go build -tags nodynamic -trimpath -ldflags="-s -w" -o /keston-social ./cmd/keston-social

# ── 3. Run it, with ffmpeg (videos are processed: api/internal/worker), as a
# non-root user. Settings come from the environment: see api/internal/config.
# apk upgrade: Alpine's security fixes come out between its base images.
FROM alpine:3.22
RUN apk upgrade --no-cache \
 && apk add --no-cache ffmpeg ca-certificates \
 && adduser -D -H -u 65532 nonroot
USER 65532:65532
COPY --from=server /keston-social /keston-social
COPY --from=build /app/dist /srv
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 CMD ["/keston-social", "healthcheck"]
ENTRYPOINT ["/keston-social"]
CMD ["serve"]
