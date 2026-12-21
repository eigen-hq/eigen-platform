#!/bin/sh
# After test runs on a machine that runs a cell, such as the test cell, keep
# the caches they fill bounded (E-609): its disk is the cell's. Elsewhere
# nothing happens. Playwright needs no rule: its install removes the browsers
# of older versions. A run that was killed leaves Go's work folder and its
# tests' temporary folders behind, and /tmp is memory on Ubuntu 26.04: they
# went to swap and filled it (E-611). Those untouched for three hours, longer
# than any run's time limit, go.
[ -e /etc/systemd/system/k3s.service ] || exit 0

# over <directory> <MiB>: the directory holds more than that.
over() { [ -d "$1" ] && [ "$(du -sm "$1" | cut -f1)" -gt "$2" ]; }

if over "$(go env GOCACHE)" 1024; then go clean -cache; fi
if over "$(go env GOMODCACHE)" 1024; then go clean -modcache; fi
if over "$(npm config get cache)" 256; then npm cache clean --force; fi
find "${TMPDIR:-/tmp}" -mindepth 1 -maxdepth 1 -type d \( -name 'go-build*' -o -name 'Test*' \) -mmin +180 -exec rm -rf {} +
