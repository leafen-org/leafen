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

# The messenger, the drive and the office are repositories of their own, which
# `sh scripts/apps.sh` puts in their folders here before the first build. The
# stages below take them from this one alone, so that a build without them
# stops here and says what to run: a COPY of a folder that isn't there fails
# first, with its name and no more.
FROM go-toolchain AS apps
WORKDIR /apps
COPY leafen-messenge[r] ./leafen-messenger/
COPY leafen-driv[e] ./leafen-drive/
COPY leafen-offic[e] ./leafen-office/
RUN for app in leafen-messenger leafen-drive leafen-office; do \
      if [ ! -f "$app/go.mod" ]; then \
        echo "$app isn't here. Run 'sh scripts/apps.sh' in this folder, then build again." >&2; exit 1; \
      fi; done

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
# apps of their own, each built with packages of its own (messenger-web/ in
# leafen-messenger/, drive-web/ in leafen-drive/, office-web/ in
# leafen-office/, platform-web/). Each lies where a checkout has it: they reach
# shared-web/ and the build's checks by their place in the tree.
COPY --from=apps /apps/leafen-messenger/messenger-web/package.json /apps/leafen-messenger/messenger-web/package-lock.json /src/leafen-messenger/messenger-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/leafen-messenger/messenger-web ci --ignore-scripts
COPY --from=apps /apps/leafen-drive/drive-web/package.json /apps/leafen-drive/drive-web/package-lock.json /src/leafen-drive/drive-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/leafen-drive/drive-web ci --ignore-scripts
COPY --from=apps /apps/leafen-office/office-web/package.json /apps/leafen-office/office-web/package-lock.json /src/leafen-office/office-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/leafen-office/office-web ci --ignore-scripts
COPY platform-web/package.json platform-web/package-lock.json /src/platform-web/
RUN --mount=type=cache,target=/root/.npm npm --prefix /src/platform-web ci --ignore-scripts
# The whole source tree, as a checkout has it: the web build's checks read
# across it (Go sources, go.mod, contracts, scripts, the screen words, the
# app SDK, the apps' screens), and a list of folders here falls behind
# the next check that reads another file. .dockerignore leaves out only what
# no build reads.
COPY . /src
RUN npm run build
RUN npm --prefix /src/leafen-messenger/messenger-web run build
RUN npm --prefix /src/leafen-drive/drive-web run build
RUN npm --prefix /src/leafen-office/office-web run build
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
# The messenger, the drive and the office are Go modules of their own too,
# which go.mod finds in their folders (the office's needs no other module).
COPY --from=apps /apps/leafen-messenger/go.mod /apps/leafen-messenger/go.sum ./leafen-messenger/
COPY --from=apps /apps/leafen-drive/go.mod /apps/leafen-drive/go.sum ./leafen-drive/
COPY --from=apps /apps/leafen-office/go.mod ./leafen-office/
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY LICENSE ./LICENSE
COPY NOTICE ./NOTICE
COPY internal ./internal
# The messenger's server and the drive's.
COPY --from=apps /apps/leafen-messenger/messenger ./leafen-messenger/messenger
COPY --from=apps /apps/leafen-drive/drive ./leafen-drive/drive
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
COPY --from=apps /apps/leafen-office/office-editor/embed.go /apps/leafen-office/office-editor/leafen-app.json ./leafen-office/office-editor/
COPY --from=apps /apps/leafen-office/office-editor/ui ./leafen-office/office-editor/ui
COPY --from=apps /apps/leafen-office/office-editor/templates ./leafen-office/office-editor/templates
COPY --from=apps /apps/leafen-office/hwp-viewer/embed.go /apps/leafen-office/hwp-viewer/leafen-app.json ./leafen-office/hwp-viewer/
COPY --from=apps /apps/leafen-office/hwp-viewer/ui ./leafen-office/hwp-viewer/ui
COPY --from=apps /apps/leafen-office/hwp-viewer/templates ./leafen-office/hwp-viewer/templates
COPY web/embed.go web/notices.go web/notices_noapps.go web/starter_words.go ./web/
COPY --from=web-builder /starter-words/src ./web/src
COPY web/notices ./web/notices
COPY --from=web-builder /src/web/dist ./web/dist
COPY --from=apps /apps/leafen-messenger/messenger-web/embed.go /apps/leafen-messenger/messenger-web/dist-missing.html ./leafen-messenger/messenger-web/
COPY --from=web-builder /src/leafen-messenger/messenger-web/dist ./leafen-messenger/messenger-web/dist
COPY --from=apps /apps/leafen-drive/drive-web/embed.go /apps/leafen-drive/drive-web/dist-missing.html ./leafen-drive/drive-web/
COPY --from=web-builder /src/leafen-drive/drive-web/dist ./leafen-drive/drive-web/dist
COPY --from=apps /apps/leafen-office/office-web/embed.go /apps/leafen-office/office-web/dist-missing.html ./leafen-office/office-web/
COPY --from=web-builder /src/leafen-office/office-web/dist ./leafen-office/office-web/dist
COPY platform-web/embed.go platform-web/dist-missing.html ./platform-web/
COPY shared-web/words.go ./shared-web/
COPY shared-web/src/appsUnsentMoved.js ./shared-web/src/
COPY shared-web/src/locales ./shared-web/src/locales
COPY --from=web-builder /src/platform-web/dist ./platform-web/dist
COPY cmd/leafen ./cmd/leafen
# A release image is built with LEAFEN_BUILD_TAGS=leafen_release and the
# release's version (as web/package.json's), which trusts only the production
# signing keys (internal/app/release_keys.go). Built from source without them
# it is a development build, its version marked "-dev": a release version
# without the tag would trust the development keys, and refuses to start.
ARG LEAFEN_BUILD_TAGS=""
ARG LEAFEN_VERSION="1.0.2-dev"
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
