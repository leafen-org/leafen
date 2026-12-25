# syntax=docker/dockerfile:1.7

# Leafen in Docker: the server alone (cmd/leafen), without the desktop app's
# window — Leafen runs no agents of its own, so nothing here needs a window's
# libraries. One static executable on a distroless base: no shell, CA
# certificates and time zones, and everything in /data. It starts as root
# only to take the folders mounted for it and then runs as the data's owner,
# a user without privileges (uid 65532 on a volume, as before; the owner of
# a host folder; internal/containerstart). Agents come in from outside, by
# MCP, with their person's rights.

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS go-toolchain

FROM --platform=$BUILDPLATFORM node:22.22.0-bookworm-slim AS web-builder
# A build asked for an SBOM (the release workflow's) lists this stage too: the
# npm packages bundled into the web build, which the server embeds, are found
# here and not in the image. Without an SBOM it changes nothing.
ARG BUILDKIT_SBOM_SCAN_STAGE=true
COPY --from=go-toolchain /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}"
# Several build checks are Go programs run from the module root
# (scripts/check-*, scripts/native-operation-inputs), from the root module
# alone as the server is. Another check builds Leafen's own apps' workers
# again (scripts/build-builtin-apps.mjs), each from its own Go module, and Go
# fetches the modules those name (golang.org/x/net, golang.org/x/text), so
# this stage needs the network as npm ci does. Go checks the module proxy's
# certificate against the system's trusted roots, which this slim base lacks
# (Node carries its own, so npm ci needs none): the Go stage's bundle comes
# along, from the same pinned image as the toolchain, so no package is
# fetched for it.
COPY --from=go-toolchain /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
ENV GOWORK=off
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --ignore-scripts
# The messenger's screens, the drive's and the app platform's frame are web
# apps of their own, each built with packages of its own (messenger-web/,
# drive-web/, office-web/, platform-web/).
COPY messenger-web/package.json messenger-web/package-lock.json /src/messenger-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/messenger-web ci --ignore-scripts
COPY drive-web/package.json drive-web/package-lock.json /src/drive-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/drive-web ci --ignore-scripts
COPY office-web/package.json office-web/package-lock.json /src/office-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/office-web ci --ignore-scripts
COPY platform-web/package.json platform-web/package-lock.json /src/platform-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/platform-web ci --ignore-scripts
# The whole source tree, as a checkout has it: the web build's checks read
# across it (Go sources, go.mod, contracts, scripts, the screen words, the
# app SDK, the apps' screens), and a list of folders here falls behind
# the next check that reads another file. .dockerignore leaves out only what
# no build reads.
COPY . /src
RUN npm run build
RUN npm --prefix /src/messenger-web run build
RUN npm --prefix /src/drive-web run build
RUN npm --prefix /src/office-web run build
RUN npm --prefix /src/platform-web run build
# The server reads the database starters' words from the screens' catalogs
# (web/starter_words.go): those files go on to its build, in their folders.
RUN mkdir -p /starter-words && cd /src/web && find src/locales -name databaseStarters.json -exec cp --parents {} /starter-words \;

# The server is pure Go (SQLite is modernc's), so it is built where the build
# runs, for the image's platform, with no C toolchain and no target libraries.
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS go-builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
# The server's main package is one large compile: collecting its garbage more
# often keeps it near 3 GB rather than 4.5 GB, so a Docker with 4 GiB builds it.
ENV GOWORK=off GOGC=25
COPY go.mod go.sum ./
COPY third_party ./third_party
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY LICENSE ./LICENSE
COPY NOTICE ./NOTICE
COPY internal ./internal
# The organization features, kept apart from the core.
COPY organization ./organization
COPY sdk/app ./sdk/app
# What the app platform serves an agent building an app for this server: its
# guide, and its SDK's files.
COPY docs/embed.go docs/platform-apps.md ./docs/
COPY sdk/platform ./sdk/platform
# The office's engines, which the server carries as the office's own: for
# Word, Excel and PowerPoint (Craft) and for Hangul (rhwp), each the file that
# embeds its package and the package's files.
COPY catalog-apps/office-editor/embed.go catalog-apps/office-editor/leafen-app.json ./catalog-apps/office-editor/
COPY catalog-apps/office-editor/ui ./catalog-apps/office-editor/ui
COPY catalog-apps/office-editor/templates ./catalog-apps/office-editor/templates
COPY builtin-apps/hwp-viewer/embed.go builtin-apps/hwp-viewer/leafen-app.json ./builtin-apps/hwp-viewer/
COPY builtin-apps/hwp-viewer/ui ./builtin-apps/hwp-viewer/ui
COPY builtin-apps/hwp-viewer/templates ./builtin-apps/hwp-viewer/templates
COPY web/embed.go web/notices.go web/notices_noapps.go web/starter_words.go ./web/
COPY --from=web-builder /starter-words/src ./web/src
COPY web/notices ./web/notices
COPY --from=web-builder /src/web/dist ./web/dist
COPY messenger-web/embed.go messenger-web/dist-missing.html ./messenger-web/
COPY --from=web-builder /src/messenger-web/dist ./messenger-web/dist
COPY drive-web/embed.go drive-web/dist-missing.html ./drive-web/
COPY --from=web-builder /src/drive-web/dist ./drive-web/dist
COPY office-web/embed.go office-web/dist-missing.html ./office-web/
COPY --from=web-builder /src/office-web/dist ./office-web/dist
COPY platform-web/embed.go platform-web/dist-missing.html ./platform-web/
COPY shared-web/words.go ./shared-web/
COPY shared-web/src/locales ./shared-web/src/locales
COPY --from=web-builder /src/platform-web/dist ./platform-web/dist
COPY cmd/leafen ./cmd/leafen
# A release image is built with LEAFEN_BUILD_TAGS=leafen_release and the
# release's version (as web/package.json's), which trusts only the production
# signing keys (internal/app/release_keys.go). Built from source without them
# it is a development build, its version marked "-dev": a release version
# without the tag would trust the development keys, and refuses to start.
ARG LEAFEN_BUILD_TAGS=""
ARG LEAFEN_VERSION="0.10.4-dev"
RUN --mount=type=cache,target=/root/.cache/go-build --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -buildvcs=false -tags "$LEAFEN_BUILD_TAGS" \
    -ldflags="-buildid= -X leafen.org/leafen/internal/app.leafenReleaseVersion=$LEAFEN_VERSION" -o /out/leafen ./cmd/leafen
RUN cp LICENSE /out/LICENSE && cp NOTICE /out/NOTICE && mkdir /out/data /out/backups
# The third-party notices of the edition built, as the server serves them:
# a build tagged leafen_noapps has its own.
RUN edition=""; for tag in $(echo "$LEAFEN_BUILD_TAGS" | tr ',' ' '); do \
      if [ "$tag" = leafen_noapps ]; then edition="-noapps"; fi; done; \
    cp "web/notices/THIRD-PARTY-NOTICES${edition}.txt" /out/THIRD-PARTY-NOTICES.txt

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.licenses="AGPL-3.0-only"
COPY --from=go-builder /out/leafen /usr/local/bin/leafen
COPY --from=go-builder /out/LICENSE /usr/share/licenses/leafen/LICENSE
COPY --from=go-builder /out/NOTICE /usr/share/licenses/leafen/NOTICE
COPY --from=go-builder /out/THIRD-PARTY-NOTICES.txt /usr/share/licenses/leafen/THIRD-PARTY-NOTICES.txt
# The data folder, the user's to write, and the backups' folder beside it
# (compose.yaml's "leafen-backups" volume): a new volume mounted there takes
# its owner, so backups are written there with nothing to set up.
COPY --from=go-builder --chown=65532:65532 /out/data /data
COPY --from=go-builder --chown=65532:65532 /out/backups /backups
# Temporary files go into the data volume too (Leafen makes the folder as it
# starts), so the image writes nothing outside it.
ENV LEAFEN_CONTAINER_RUNTIME=1 \
    LEAFEN_SETUP_OPEN_MODE=print \
    TMPDIR=/data/.leafen_temp
# Every command run in the container works on that data without --dir
# (`docker compose exec leafen leafen setup status`, backup, restore,
# account, connect): their data folder, "data" in the working directory
# unless --dir names another, is then /data. The base's own,
# /home/nonroot, had them leave a request in an empty folder there and wait
# for a server that never answered.
WORKDIR /
# Root, so that a folder of the host mounted at /data or /backups works
# whoever owns it (one Docker makes is root's, a NAS's is one of its
# accounts'): the program takes those folders and becomes the data's owner
# before it opens anything in them, for `docker exec … leafen <command>` too
# (internal/containerstart). --user, or a platform's user setting, starts it
# as that user instead, which then changes nothing. Kubernetes refuses a pod
# with runAsNonRoot and no runAsUser for an image that starts as root: give
# it runAsUser 65532 (and fsGroup 65532), as for any image (docs/self-hosting.md).
USER 0:0
VOLUME ["/data"]
EXPOSE 8090
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/leafen"]
CMD ["serve", "--http=0.0.0.0:8090", "--dir=/data"]
