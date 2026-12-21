#!/bin/sh
# After test runs on a machine that runs a cell, such as the test cell, keep
# the caches they fill bounded (E-609): its disk is the cell's. Elsewhere
# nothing happens. Playwright needs no rule: its install removes the browsers
# of older versions.
[ -e /etc/systemd/system/k3s.service ] || exit 0

# over <directory> <MiB>: the directory holds more than that.
over() { [ -d "$1" ] && [ "$(du -sm "$1" | cut -f1)" -gt "$2" ]; }

if over "$(go env GOCACHE)" 1024; then go clean -cache; fi
if over "$(go env GOMODCACHE)" 1024; then go clean -modcache; fi
if over "$(npm config get cache)" 256; then npm cache clean --force; fi
