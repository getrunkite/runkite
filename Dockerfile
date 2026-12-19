# Multi-stage build for the Runkite control plane (Go).
# Uses modernc.org/sqlite (pure Go) so CGO is not required.
# Final stage runs as a non-root user (uid 65532).

FROM golang:1.26.12-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
# .dockerignore excludes .git, so the image cannot read the SHA from
# the repo. Callers (release.yml) pass GIT_COMMIT; local `docker build`
# without the arg stamps "docker".
ARG GIT_COMMIT=docker
ARG BUILD_TIME
RUN BUILD_TIME="${BUILD_TIME:-$(date -u +"%Y-%m-%dT%H:%M:%SZ")}" && \
    CGO_ENABLED=0 go build \
      -ldflags "-X main.Version=${VERSION} -X main.GitCommit=${GIT_COMMIT} -X main.BuildTime=${BUILD_TIME}" \
      -o runkite ./cmd/

# Keep example registrations in the plane. Only the TypeScript runner
# installs their dependencies from the original checkout.
RUN find /app/examples -name package-lock.json -delete

# Pin the multi-platform index. The static runtime has CA roots and no shell.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.licenses="Apache-2.0"

COPY --from=builder /app/runkite /usr/local/bin/runkite
COPY --from=builder /app/LICENSE /app/NOTICE /usr/local/share/licenses/runkite/
COPY --from=builder /app/internal/adminui/dist/licenses/ /usr/local/share/licenses/runkite/fonts/
COPY --from=builder /app/spec/third-party/ /usr/local/share/licenses/runkite/spec/
COPY --from=builder --chown=65532:65532 /app/examples /app/examples

# SQLite default path when POSTGRES_DSN/MYSQL_DSN/MONGO_URI are unset --
# /tmp is world-writable so the non-root user can create the DB file
# without a separate volume. Compose stacks that use Postgres ignore this.
ENV DATABASE_PATH=/tmp/runkite.db
WORKDIR /app

USER 65532:65532

EXPOSE 2026 50051
ENTRYPOINT ["/usr/local/bin/runkite"]
CMD ["serve"]
