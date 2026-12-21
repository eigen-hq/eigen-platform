package vulns

// offline are the scanner's flags that keep it in the cell: no database
// download, no lookup of a package, no check for its own updates and no
// telemetry (both of the last go to check.trivy.dev unless both are off).
const offline = "--skip-db-update --skip-java-db-update --offline-scan --disable-telemetry --skip-version-check --quiet"

// SBOMScript makes the SBOM of the image in /work/image.tar, beside its
// package list (E-463): the packages once, so each night's scan needs only
// the SBOM and the database. A failure leaves no SBOM; the log says why.
const SBOMScript = `export HOME=/work TMPDIR=/work
[ ! -e /work/image.tar.unread ] || exit 0
trivy image --input /work/image.tar --format cyclonedx --output /work/sbom.json --cache-dir /work/trivy ` + offline + ` > /work/sbom.log 2>&1 || rm -f /work/sbom.json
rm -rf /work/trivy
exit 0`

// ScanScript scans each SBOM in /work/sbom against the database in
// /work/cache/db: a report per image in /work/out, or its log.
const ScanScript = `export HOME=/work TMPDIR=/work
for f in /work/sbom/*.json; do
  [ -e "$f" ] || continue
  h=$(basename "$f" .json)
  trivy sbom --cache-dir /work/cache ` + offline + ` --format json --output "/work/out/$h.json" "$f" > "/work/out/$h.log" 2>&1 || rm -f "/work/out/$h.json"
done
exit 0`
