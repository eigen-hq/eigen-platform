# Sourced first by the tests that turn the machine they run on into a cell.
# Such a machine is thrown away afterwards, and what is on it may go with it.
# A folder of somebody else's that is mounted here must not, so none of them
# starts beside one: whatever deletes too much would reach into it (E-1116).
# shellcheck shell=bash
theirs=$(findmnt -rno TARGET,FSTYPE | awk '$2 ~ /^(nfs4?|cifs|smb3|9p|virtiofs|vboxsf|ceph|glusterfs|fuse\..+)$/ && $2 !~ /^fuse\.(lxcfs|snapfuse|portal)$/ {print $1}')
[ -z "$theirs" ] || { echo "this test needs a machine it may keep, and here somebody else's folder is mounted: $(xargs <<<"$theirs")" >&2; exit 1; }
