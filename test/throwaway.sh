# Sourced first by the tests that turn the machine they run on into a cell.
# They cut its power, fill its disk and delete files at the backup target, and
# the machine is thrown away afterwards with what is on it. So none of them
# starts unless someone says that it is made for the test, nor beside a folder
# of somebody else's: whatever deletes too much would reach into it (E-1116),
# nor where a cell is.
# shellcheck shell=bash
# not_throwaway says why this machine is none of that kind, nothing if it is.
not_throwaway() {
  local theirs d
  [ "${CELL_TEST_MACHINE:-}" = throwaway ] || { echo "say that this machine is made for the test and holds nothing of anyone's: CELL_TEST_MACHINE=throwaway"; return; }
  theirs=$(findmnt -rno FSTYPE,TARGET) || { echo "it does not say what is mounted on it"; return; }
  theirs=$(awk '$1 ~ /^(nfs4?|cifs|smb3|9p|virtiofs|vboxsf|ceph|glusterfs|fuse\..+)$/ && $1 !~ /^fuse\.(lxcfs|snapfuse|portal)$/ {print $2}' <<<"$theirs")
  [ -z "$theirs" ] || { echo "somebody else's folder is mounted here: $(xargs <<<"$theirs")"; return; }
  for d in ${CELL_TEST_HELD:-/var/lib/rancher /var/lib/longhorn /var/lib/cell /opt/cell}; do
    [ ! -e "$d" ] || { echo "a cell runs here, or did: $d"; return; }
  done
}
why=$(not_throwaway)
[ -z "$why" ] || { echo "this test needs a machine it may keep; nothing was touched: $why" >&2; exit 1; }
