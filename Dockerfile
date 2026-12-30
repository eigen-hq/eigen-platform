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
# The mock, which the unit tests run, reads the guide (E-412), and a unit test
# reads the problems the product solves (E-1300).
COPY docs/guide /src/docs/guide
COPY docs/problems.md /src/docs/problems.md
# The mock's capability list and the words of the first setup come from the Go
# source (E-464, E-680).
COPY internal/api/mytools.json /src/internal/api/mytools.json
COPY internal/capability/capability.go internal/capability/company.go /src/internal/capability/
# The check compares what a yes says with the words the platform has for it
# (E-1282).
COPY internal/say/deeds /src/internal/say/deeds
# The made-up cell in German reads what the platform says from here.
COPY internal/elsewhere/testdata/steps.json /src/internal/elsewhere/testdata/steps.json
COPY internal/say/de /src/internal/say/de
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
ADD --checksum=sha256:a737d3f96657a3cb966e2088b1331661634ba185cf4ee090d22f229f76b6eee1 https://github.com/eigen-hq/eigen-start/releases/download/v0.1.60/start.tar.gz /start.tar.gz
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
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags=-s -o /out/ ./cmd/platform ./cmd/helpers ./cmd/light ./cmd/bridge ./cmd/computer
# Each program is a link to the binary that holds it (E-1111).
RUN mkdir /out/programs && cd /out/programs && \
    ln -s platform operator && ln -s platform api && \
    ln -s helpers agent && ln -s helpers connector && ln -s helpers filescan && \
    ln -s helpers hostports && ln -s helpers mailgate && ln -s helpers source && \
    ln -s light mover && ln -s light names && ln -s light sensor
# The program for people's computers, for both processors in either image:
# an office's computers need not have the server's (E-830).
RUN --mount=type=cache,target=/root/.cache/go-build for arch in amd64 arm64; do CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags=-s -o /out/devices/linux-$arch ./cmd/device || exit 1; done
# The command for the terminal, which the cell hands out for macOS and Linux
# (E-1890).
RUN --mount=type=cache,target=/root/.cache/go-build for system in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64; do CGO_ENABLED=0 GOOS=${system%-*} GOARCH=${system#*-} go build -trimpath -ldflags=-s -o /out/commands/$system ./cmd/cli || exit 1; done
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
# What a new cell's list of malicious packages starts from (E-1228).
COPY internal/malware/index.gz /malware-index.gz
COPY internal/malware/index.NOTICE /notices/malware-index/NOTICE
COPY --from=build /out/platform /platform
COPY --from=build /out/helpers /helpers
COPY --from=build /out/light /light
# What makes an app's image its computer (E-1616).
COPY --from=build /out/computer /computer
COPY --from=build /out/programs /
COPY --from=build /out/devices /devices
COPY --from=build /out/commands /commands
COPY --from=console /src/console/dist /console
COPY --from=start /start /start
COPY --from=build /out/notices /notices
COPY --from=console /notices/console /notices/console
COPY --from=start /notices/start /notices/start
ENTRYPOINT ["/operator"]
