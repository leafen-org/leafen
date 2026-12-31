# The builder of the Linux desktop app's packages on a computer that isn't
# Linux (scripts/package-desktop-linux.mjs): Ubuntu 24.04 of the computer's
# own architecture with the target's compiler, and the target's GTK 4 and
# WebKitGTK 6.0 in a folder of their own.
FROM golang:1.27.5-bookworm AS go
FROM node:22.22.0-bookworm-slim AS node

FROM ubuntu:24.04
ARG LEAFEN_ARCH=amd64
RUN apt-get update -q && apt-get install -y -q --no-install-recommends \
      binutils ca-certificates curl dpkg-dev gcc gcc-x86-64-linux-gnu gcc-aarch64-linux-gnu git \
      libglib2.0-bin patchelf pkg-config squashfs-tools ubuntu-keyring zsync \
 && rm -rf /var/lib/apt/lists/*
COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY sysroot.sh /sysroot.sh
RUN sh /sysroot.sh "$LEAFEN_ARCH" /sysroot && rm -rf /sysroot/.apt
ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ENV GOTOOLCHAIN=local GOPATH=/go GOCACHE=/go/build LEAFEN_APPIMAGE_RUNTIME_CACHE=/go/appimage LEAFEN_LINUX_SYSROOT=/sysroot
WORKDIR /leafen
