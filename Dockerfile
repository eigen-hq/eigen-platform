# Two images from one build: the operator with the platform API, the web
# console, the start page, the ops agent, the naming service, the mail server's gate, the
# connectors and the mover (default target), and the loopback bridge of local cells (target bridge).
# Separate images keep operator updates from restarting app pods that carry
# the bridge. The console and the binaries are built on the build machine and
# cross-compiled for the target, so one build makes amd64 and arm64 without
# emulation (E-216).
FROM --platform=$BUILDPLATFORM node:26.13.1-trixie-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 AS console
WORKDIR /src/console
COPY console/package.json console/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY api/openapi.yaml /src/api/openapi.yaml
# The mock, which the unit tests run, reads the guide (E-412).
COPY docs/guide /src/docs/guide
# The mock's capability list and the words of the first setup come from the Go
# source (E-464, E-680).
COPY internal/capability/capability.go internal/capability/company.go /src/internal/capability/
COPY console ./
RUN npm run build
# The license and notice files of every package the console ships (E-551);
# of a package without one (a few small MIT ones), its package.json, which
# names its license and author.
RUN npm ls --omit=dev --all --parseable | tail -n +2 | while read -r dir; do \
      to="/notices/console/${dir#/src/console/node_modules/}" && mkdir -p "$to" && \
      find "$dir" -maxdepth 1 -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) -exec cp {} "$to/" \; && \
      { [ -n "$(ls "$to")" ] || cp "$dir/package.json" "$to/"; }; \
    done

# The start page (E-981), built and released by its own repo. The checksum
# pins the file: a release that changes it stops the build.
FROM --platform=$BUILDPLATFORM node:26.13.1-trixie-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 AS start
ADD --checksum=sha256:6abf9f736393706ed3b3e4c6b05ab9d41f96c6fc56c4899f140d628f7ffd94bb https://github.com/eigen-hq/eigen-start/releases/download/v0.1.8/start.tar.gz /start.tar.gz
RUN tar -xzf /start.tar.gz -C /

FROM --platform=$BUILDPLATFORM golang:1.27.4-trixie@sha256:430985542100b871e108ccc00e8dcc5eef08ca14ee5825e98ebf563d8ffec4ee AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api api
COPY catalog catalog
COPY cmd cmd
COPY deploy/deploy.go deploy/node.sh deploy/remove.sh deploy/ui.sh deploy/versions.env deploy/
COPY docs/guide docs/guide
COPY internal internal
ARG TARGETOS TARGETARCH
# The Go build cache is keyed by the hash of every input (sources, flags,
# target): a changed file always compiles again, a cached result is only
# reused for identical inputs. The workflow keeps it between runs (E-253).
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags=-s -o /out/ ./cmd/operator ./cmd/bridge ./cmd/api ./cmd/agent ./cmd/names ./cmd/source ./cmd/hostports ./cmd/mailgate ./cmd/filescan ./cmd/connector ./cmd/sensor ./cmd/mover
# The program for people's computers, for both processors in either image:
# an office's computers need not have the server's (E-830).
RUN --mount=type=cache,target=/root/.cache/go-build for arch in amd64 arm64; do CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags=-s -o /out/devices/linux-$arch ./cmd/device || exit 1; done
# The license and notice files of every Go module the binaries link
# (E-551); a module without one stops the build.
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/... | sort -u | while read -r mod dir; do \
      to="/out/notices/go/$mod" && mkdir -p "$to" && \
      find "$dir" -maxdepth 1 -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) -exec cp {} "$to/" \; && \
      [ -n "$(ls "$to")" ] || { echo "no license file in $mod" >&2; exit 1; }; \
    done

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS bridge
COPY --from=build /out/bridge /bridge
COPY --from=build /out/notices /notices
ENTRYPOINT ["/bridge"]

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS operator
LABEL org.opencontainers.image.source=https://github.com/eigen-hq/eigen-platform \
      org.opencontainers.image.licenses=AGPL-3.0-only
COPY --from=build /out/operator /operator
COPY --from=build /out/api /api
COPY --from=build /out/agent /agent
COPY --from=build /out/names /names
COPY --from=build /out/source /source
COPY --from=build /out/hostports /hostports
COPY --from=build /out/mailgate /mailgate
COPY --from=build /out/filescan /filescan
COPY --from=build /out/connector /connector
COPY --from=build /out/sensor /sensor
COPY --from=build /out/mover /mover
COPY --from=build /out/devices /devices
COPY --from=console /src/console/dist /console
COPY --from=start /start /start
COPY --from=build /out/notices /notices
COPY --from=console /notices/console /notices/console
COPY --from=start /notices/start /notices/start
ENTRYPOINT ["/operator"]
