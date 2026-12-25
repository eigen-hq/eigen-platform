#!/usr/bin/env bash
# Prints what an installation of this release downloads on a machine like this
# one, a line each: the name it is kept under, its address and "once" for a
# program, which is downloaded only where another version runs. get.sh has all
# of it on the disk before a release takes the place of another (E-1052).
# CELL_STORAGE is the cell's. lib_test.sh compares it with the calls of fetch.
set -euo pipefail
source "$(dirname "$0")/versions.env"
case $(uname -m) in
  x86_64) k3s=k3s k3s_sum=$K3S_SHA256_AMD64 gvisor_sum=$GVISOR_SHA256_AMD64 arch=amd64 flux_sum=$FLUX_SHA256_AMD64 ;;
  aarch64) k3s=k3s-arm64 k3s_sum=$K3S_SHA256_ARM64 gvisor_sum=$GVISOR_SHA256_ARM64 arch=arm64 flux_sum=$FLUX_SHA256_ARM64 ;;
  *) exit 0 ;; # the installer refuses it
esac
cat <<LIST
$CERT_MANAGER_SHA256 https://github.com/cert-manager/cert-manager/releases/download/$CERT_MANAGER_VERSION/cert-manager.yaml
$CNPG_SHA256 https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v$CNPG_VERSION/cnpg-$CNPG_VERSION.yaml
$BARMAN_PLUGIN_SHA256 https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/v$BARMAN_PLUGIN_VERSION/manifest.yaml
$K3S_INSTALL_SHA256 https://raw.githubusercontent.com/k3s-io/k3s/$K3S_VERSION/install.sh once
$k3s_sum https://github.com/k3s-io/k3s/releases/download/${K3S_VERSION/+/%2B}/$k3s once
$gvisor_sum https://storage.googleapis.com/gvisor/releases/release/$GVISOR_VERSION/$(uname -m)/gvisor.tar.bz2 once
$flux_sum https://github.com/fluxcd/flux2/releases/download/v$FLUX_VERSION/flux_${FLUX_VERSION}_linux_$arch.tar.gz once
LIST
[ "${CELL_STORAGE:-longhorn}" = longhorn ] || exit 0
# Folders of a git repository, which kustomize puts together (snapshotter in lib.sh).
for folder in client/config/crd deploy/kubernetes/snapshot-controller; do
  echo "$EXTERNAL_SNAPSHOTTER_COMMIT-${folder##*/} https://github.com/kubernetes-csi/external-snapshotter/$folder?ref=$EXTERNAL_SNAPSHOTTER_COMMIT"
done
