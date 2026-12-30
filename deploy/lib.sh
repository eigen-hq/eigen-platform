# Helpers for bootstrap.sh. Sourced, not executed. Tested by lib_test.sh.

# shellcheck source=ui.sh
source "$(dirname "${BASH_SOURCE[0]}")/ui.sh"
# shellcheck source=words.sh
source "$(dirname "${BASH_SOURCE[0]}")/words.sh"

# render prints deploy/base/<file> with ${VAR} replaced from the environment,
# ${VAR:-word} with word while VAR is empty; an unset variable is an error.
render() {
  perl -pe 's/\$\{([A-Z][A-Z0-9_]*)(?::-([^}]*))?\}/defined $ENV{$1} ? ($ENV{$1} eq "" && defined $2 ? $2 : $ENV{$1}) : die "unset variable $1\n"/ge' "$BASE_DIR/$1" | pin_images lax
}

# pin_images adds the digest from images.lock to every repository:tag of the
# manifests on stdin (E-76). The mode is "lax" or "strict". Strict makes an
# "image:" field without a digest afterwards an error: use it for manifests
# downloaded from upstream.
# Images that images.lock does not list pass unchanged (our own image).
pin_images() {
  perl -e '
    my ($lock, $mode) = @ARGV;
    my $strict = $mode eq "strict";
    @ARGV = ();
    open my $l, "<", $lock or die "images.lock: $!\n";
    my %d;
    while (<$l>) {
      next if /^\s*(#|$)/;
      m{^([^\s@]+)@(sha256:[0-9a-f]{64})\s*$} or die "images.lock: bad line: $_";
      $d{$1} = $2;
    }
    my (@bad, $out);
    while (<STDIN>) {
      s{([A-Za-z0-9._/-]+:[A-Za-z0-9._-]+)(?![A-Za-z0-9._@-])}{exists $d{$1} ? "$1\@$d{$1}" : $1}ge;
      if ($strict && /^\s*-?\s*image:\s+"?([^"\s#]+)/) { my $i = $1; push @bad, $i unless $i =~ /\@sha256:/ }
      # What is named by its digest never changes: the copy on the machine
      # does, also while the internet is away (E-1065).
      s/^(\s*-?\s*imagePullPolicy:\s+)"?Always"?\s*$/$1IfNotPresent\n/ if $strict;
      $out .= $_;
    }
    # Nothing reaches stdout (and so kubectl) when an image is unpinned.
    if (@bad) { warn "unpinned images: @bad (add them to images.lock)\n"; exit 1 }
    print $out;
  ' "${CELL_IMAGES_LOCK:-$BASE_DIR/../images.lock}" "$1"
}
# alone switches the election of a leader off in the Deployments on stdin that
# hold one: each of these programs wrote to the cluster every few seconds that
# it still leads, though it is the only one (E-1121). An update stops the old
# pod before it starts the new one.
alone() {
  perl -0777 -pe '
    $_ = join "---\n", map {
      if (/^kind: Deployment$/m) {
        my $n = s/^( *- )"?--(leader-elect|enable-leader-election|leader-election)(=true)?"?$/$1--$2=false/mg;
        $n += s/^( *- )--leader-election-namespace=\S+$/$1--leader-elect=false/mg;
        s/^spec:\n/spec:\n  strategy: {type: RollingUpdate, rollingUpdate: {maxSurge: 0, maxUnavailable: 1}}\n/m if $n && !/^  strategy:/m;
      }
      $_
    } split /^---\n/m;
  '
}
# on_server runs every Deployment of a manifest on the first machine, with the
# platform (E-240), as one pod, alone.
on_server() {
  local d
  d=$(mktemp -d)
  alone >"$d/all.yaml"
  cat >"$d/kustomization.yaml" <<'EOF'
resources: [all.yaml]
patches:
  - target: {kind: Deployment}
    patch: |
      apiVersion: apps/v1
      kind: Deployment
      metadata: {name: any}
      spec: {replicas: 1, template: {spec: {nodeSelector: {node-role.kubernetes.io/control-plane: "true"}}}}
EOF
  kubectl kustomize "$d" && rm -rf "$d"
}

# new_claims leaves out of the manifests on stdin the volume claims that are
# there already: the cell grows them before they run full (E-942), and a claim
# that asks for less than it has is refused.
new_claims() {
  perl -0777 -ne '
    for my $doc (split /^---\n/m) {
      if ($doc =~ /^kind: PersistentVolumeClaim$/m) {
        my ($name) = $doc =~ /^  name: (\S+)$/m;
        my ($ns) = $doc =~ /^  namespace: (\S+)$/m;
        my $there = `kubectl -n $ns get pvc $name --ignore-not-found -o name`;
        die "cannot tell whether the volume $name is there\n" if $?;
        next if $there;
      }
      print "---\n", $doc;
    }
  '
}
apply() { render "$1" | new_claims | kubectl apply -f - >/dev/null; }

# flux_manifest prints the two controllers of Flux the cell uses, as Flux's own
# program writes them. The program has 80 MB and no other use here, so it does
# not stay; what it wrote does, for the next run (E-1120).
flux_kept=/var/lib/cell/flux
flux_manifest() {
  local kept=$flux_kept-$FLUX_VERSION.yaml dir arch flux_sum flux=flux
  if [ -s "$kept" ]; then
    cat "$kept"
    return
  fi
  dir=$(mktemp -d)
  if [ "$(flux version --client 2>/dev/null | awk '{print $2}')" != "v$FLUX_VERSION" ]; then
    case $(uname -m) in
      x86_64) arch=amd64 flux_sum=$FLUX_SHA256_AMD64 ;;
      aarch64 | arm64) arch=arm64 flux_sum=$FLUX_SHA256_ARM64 ;;
      *) refuse "Flux has no pinned build for $(uname -m)" ;;
    esac
    fetch "https://github.com/fluxcd/flux2/releases/download/v$FLUX_VERSION/flux_${FLUX_VERSION}_linux_$arch.tar.gz" "$flux_sum" | tar xz -C "$dir" flux || return
    flux=$dir/flux
  fi
  "$flux" install --version="v$FLUX_VERSION" --components=source-controller,helm-controller --export >"$dir/manifest" || return
  if [ -d "${kept%/*}" ]; then
    rm -f "$flux_kept"-*.yaml
    cp "$dir/manifest" "$kept.new" && mv "$kept.new" "$kept"
  fi
  cat "$dir/manifest"
  rm -rf "$dir"
}

# apply_stopped <file> <deployment>... applies a file with services that run
# only once something uses them (E-797): the first time they come stopped, and
# the operator starts them. Their files name no replicas. A service made
# running and stopped right after would still have its image downloaded
# (E-1112), so it is made with none, and then the file is noted as applied:
# the next run finds no replicas in either and leaves them alone.
apply_stopped() {
  local file=$1 name new=()
  shift
  for name in "$@"; do
    [ -n "$(kubectl -n cell-system get deployment "$name" --ignore-not-found -o name)" ] || new+=("$name")
  done
  if [ "${#new[@]}" = 0 ]; then apply "$file"; return; fi
  render "$file" | new_claims | without_pods "${new[@]}" | kubectl apply -f - >/dev/null
  # Only the services: what is noted this way looks changed to the next apply,
  # and a changed configuration starts its service again (E-1234).
  render "$file" | only_deployments "${new[@]}" | kubectl apply set-last-applied -f - >/dev/null
}
# only_deployments <name>... keeps of the manifests on stdin these Deployments.
only_deployments() {
  names="$*" perl -0777 -ne '
    my %want = map { $_ => 1 } split / /, $ENV{names};
    print map { "---\n$_" } grep { /^kind: Deployment$/m && /^  name: (\S+)$/m && $want{$1} } split /^---\n/m'
}
# without_pods <deployment>... gives these Deployments of the manifests on
# stdin no replicas.
without_pods() {
  local d name
  d=$(mktemp -d)
  cat >"$d/all.yaml"
  { printf 'resources: [all.yaml]\nreplicas:\n'; for name in "$@"; do printf '  - {name: %s, count: 0}\n' "$name"; done; } >"$d/kustomization.yaml"
  kubectl kustomize "$d" && rm -rf "$d"
}

# keep_pods <namespace> <deployment>... gives these Deployments of the manifests
# on stdin the pods they have, and none when they are new: the operator says
# how many they need (E-1129).
keep_pods() {
  local ns=$1 d name pods
  shift
  d=$(mktemp -d)
  cat >"$d/all.yaml"
  printf 'resources: [all.yaml]\nreplicas:\n' >"$d/kustomization.yaml"
  for name in "$@"; do
    pods=$(kubectl -n "$ns" get deployment "$name" --ignore-not-found -o 'jsonpath={.spec.replicas}') || return
    printf '  - {name: %s, count: %d}\n' "$name" "${pods:-0}" >>"$d/kustomization.yaml"
  done
  kubectl kustomize "$d" && rm -rf "$d"
}

# bring_format runs base/format.yaml to its end, takes away what the release
# no longer runs, and the job with its rights again. The change policies let
# the job through, so this release's come first; a new cell has none to pass.
bring_format() {
  local end out="" failed=0 kind ns name
  api_next=""
  ! kubectl get crd apps.cell.internal >/dev/null 2>&1 || apply change-approval.yaml
  kubectl -n cell-system delete job cell-format --ignore-not-found >/dev/null
  apply format.yaml
  end=$(($(date +%s) + 900))
  while :; do
    out=$(kubectl -n cell-system get job cell-format -o jsonpath='{range .status.conditions[?(@.status=="True")]}{.type} {end}' 2>/dev/null) || out=""
    case $out in *Complete*) break ;; *Failed*) failed=1 && break ;; esac
    [ "$(date +%s)" -lt "$end" ] || { failed=1 && break; }
    sleep 1
  done
  out=$(kubectl -n cell-system logs job/cell-format --tail=200 2>&1) || true
  render format.yaml | kubectl delete --ignore-not-found -f - >/dev/null
  [ "$failed" = 0 ] || die "the cell's data did not come into this release's format: $out"
  ! grep -xq "next cell-api" <<<"$out" || api_next=1
  while read -r kind ns name; do
    [ "$ns" != - ] || ns=default # kubectl ignores it for what has no namespace
    kubectl -n "$ns" delete "$kind" "$name" --ignore-not-found >/dev/null || note "$kind $name of an earlier release is still there"
  done < <(sed -n 's/^gone //p' <<<"$out")
}

# retry covers webhooks and CRDs that need a moment after install: it tries
# again every second in the first minute, then every five.
retry() {
  local n=1
  while [ "$n" -lt "${RETRY_ATTEMPTS:-111}" ]; do
    "$@" 2>/dev/null && return 0
    sleep "${RETRY_DELAY:-$((n > 60 ? 5 : 1))}"
    n=$((n + 1))
  done
  "$@" && return 0 # the last attempt shows its errors
  local rc=$?
  # A failed run names this command, not retry's "$@".
  [ -s "$CELL_STEP_FILE.cmd" ] || printf '%s' "$*" >"$CELL_STEP_FILE.cmd"
  return "$rc"
}

# database_serves <cluster> <what> waits for a database of the platform. The
# operator makes it (E-537, E-871), from a lost cell's archive when the backup
# target holds one, which takes a few minutes. A standby on another machine
# may still be on its way: one instance serving is enough. It serves from this
# release's image: until the operator gets to it, an update's is the one from
# before, and would say nothing about the new one (E-1220). One of an earlier
# major version runs on that first and then moves (E-1431); one that the
# operator holds back from this image serves as it is.
database_serves() {
  local why image
  image=$(kubectl -n cell-system get deployment cell-operator -o 'jsonpath={.spec.template.spec.containers[0].env[?(@.name=="PLATFORM_POSTGRES_IMAGE")].value}')
  one_serves() {
    kubectl -n cell-system get pods -l "cnpg.io/cluster=$1,cnpg.io/podRole=instance" \
      -o 'jsonpath={range .items[*]}{.spec.containers[?(@.name=="postgres")].image} {.status.containerStatuses[?(@.name=="postgres")].ready}{"\n"}{end}' |
      grep -xF "$image true" >/dev/null || one_held "$1"
  }
  one_held() {
    kubectl -n cell-system get cluster "$1" -o 'jsonpath={.metadata.annotations.cell\.internal/version-held}{"\n"}' | grep -F "$image " >/dev/null &&
      kubectl -n cell-system get pods -l "cnpg.io/cluster=$1,cnpg.io/podRole=instance" \
        -o 'jsonpath={range .items[*]}{.status.containerStatuses[?(@.name=="postgres")].ready}{"\n"}{end}' | grep -x true >/dev/null
  }
  ! RETRY_ATTEMPTS=348 retry one_serves "$1" || return 0
  why=$(operator_error "$1: ")
  die "$2 did not start: ${why:-see kubectl -n cell-system get cluster $1}"
}

# wait_ready <what> <namespace> <minutes> [deployment...] waits until the
# deployments (without names: all in the namespace) have rolled out, and the
# step shows how many have. The minutes count from the last service that got
# ready, not from the start: a slow machine takes longer in all, and only one
# that gets nowhere fails (E-622). Give it more than 5 minutes: that long the
# kubelet can hold back the next start of a container that failed.
wait_ready() {
  local what=$1 ns=$2 minutes=$3 end counts total=0 ready=0 best=0 why
  shift 3
  end=$(($(date +%s) + minutes * 60))
  while :; do
    # Ready is what kubectl rollout status calls rolled out (E-523): the
    # controller has seen the latest spec, every replica runs it and is
    # available, and no older one is left.
    counts=$(kubectl -n "$ns" get deployment "$@" --ignore-not-found --no-headers \
      -o custom-columns=W:.spec.replicas,A:.status.availableReplicas,G:.metadata.generation,O:.status.observedGeneration,U:.status.updatedReplicas,R:.status.replicas 2>/dev/null |
      awk '{n++} $4 != "<none>" && $4 + 0 >= $3 + 0 && $5 + 0 >= $1 + 0 && $6 + 0 <= $5 + 0 && $2 + 0 >= $5 + 0 {r++} END {print n + 0, r + 0}') || counts="$total $ready"
    read -r total ready <<<"$counts"
    # A named one the operator has not made yet counts as not ready.
    [ "$total" -ge "$#" ] || total=$#
    progress "$what: $ready of $total ready"
    if [ "$total" -gt 0 ] && [ "$ready" -eq "$total" ]; then return 0; fi
    if [ "$ready" -gt "$best" ]; then best=$ready end=$(($(date +%s) + minutes * 60)); fi
    if [ "$(date +%s)" -ge "$end" ]; then
      why=$(not_ready_why "$ns" "$@")
      die "$what did not start: $ready of $total services are ready, and no other became ready for $minutes minutes.${why:+
Why: $why}
Run the installation again: it keeps what is done and goes on here. If it stops here again, look at: kubectl -n $ns get pods"
    fi
    sleep 1
  done
}

# platform_image_here waits until the machine has the platform's image. Here
# already (a rerun, going back to the release before): no registry needed. Else
# the workflow builds a new commit of main in a few minutes: wait for it, 30
# minutes at most, the pulls included.
platform_image_here() {
  local end=$((SECONDS + 1800))
  ! k3s crictl inspecti "$OPERATOR_IMAGE" >/dev/null 2>&1 || return 0
  progress "pulling ${OPERATOR_IMAGE%@*}"
  # crictl ends with 1 on Ctrl-C: the trap makes it a stop, no new attempt.
  trap 'exit 130' INT
  until k3s crictl pull --pull-timeout "$((end - SECONDS))s" "$OPERATOR_IMAGE" >/dev/null; do
    # A last attempt gets 30 s at least (0 s would mean no limit).
    [ "$((end - SECONDS))" -gt 60 ] ||
      die "could not pull $OPERATOR_IMAGE for 30 minutes. Is the commit pushed, and did the workflow platform-image build it (the repository's Actions on GitHub)?"
    sleep 30
  done
  trap - INT
}

# identity_strategy says how the sign-in changes to its new form: the new one
# comes up beside the old one, which answers until then (E-1225). That needs
# the same version of Keycloak, since a newer one may change the database under
# the old one, and room for a second one on the first machine: 400 MiB that are
# free, which it takes at most until it answers, and the 640 MiB it asks for, or
# Kubernetes would stop an app for it. Where the apps asked for all there is,
# the old one lends it what it asked for itself (E-1252). Otherwise the old one
# stops first. One that stays as it is needs no room and lends nothing.
identity_strategy() {
  local runs
  runs=$(kubectl -n cell-system get deployment keycloak --ignore-not-found -o jsonpath='{.spec.template.spec.containers[0].image}') || runs=""
  runs=${runs%@*}
  if [ "${runs##*:}" = "$KEYCLOAK_VERSION" ] && { identity_stays || { [ "$(mib_unused)" -ge 400 ] && { [ "$(mib_unasked)" -ge 640 ] || identity_lends; }; }; }; then
    echo RollingUpdate
  else
    echo Recreate
  fi
}
# identity_stays tells whether this release runs the sign-in just as it runs
# already. The API server says it, as it fills in what the file leaves open.
identity_stays() {
  local runs next
  runs=$(kubectl -n cell-system get deployment keycloak -o jsonpath='{.spec.template}') &&
    next=$(IDENTITY_STRATEGY=RollingUpdate render identity.yaml |
      kubectl apply --dry-run=server -f - -o jsonpath='{range .items[?(@.kind=="Deployment")]}{.spec.template}{end}' 2>/dev/null) &&
    [ -n "$next" ] && [ "$runs" = "$next" ]
}
# identity_asks <memory> has the sign-in that runs ask for so much, without a
# restart; what it uses and may use stays. One that is about to go is left out.
identity_asks() {
  local pod pods
  pods=$(kubectl -n cell-system get pods -l app.kubernetes.io/name=keycloak --no-headers -o custom-columns=N:.metadata.name,D:.metadata.deletionTimestamp | awk '$2 == "<none>" {print $1}') && [ -n "$pods" ] || return 1
  for pod in $pods; do
    kubectl -n cell-system patch pod "$pod" --subresource resize -p "{\"spec\":{\"containers\":[{\"name\":\"keycloak\",\"resources\":{\"requests\":{\"memory\":\"$1\"}}}]}}" >/dev/null 2>&1 || return 1
  done
}
# identity_lends has it ask for next to nothing and waits until the machine
# counts it, a few seconds. It fails when that is not enough for a second one.
identity_lends() {
  local i asks
  identity_asks 64Mi || return 1
  for i in {1..20}; do
    asks=$(kubectl -n cell-system get pods -l app.kubernetes.io/name=keycloak -o jsonpath='{range .items[*]}{.status.containerStatuses[0].resources.requests.memory}{"\n"}{end}') || return 1
    if [ "$(sort -u <<<"$asks")" = 64Mi ]; then
      [ "$(mib_unasked)" -ge 640 ]
      return
    fi
    sleep "${RETRY_DELAY:-1}"
  done
  return 1
}
# identity_whole gives a sign-in that lent what it asked for and stayed, as
# nothing changed or the new one was taken back, its own again.
identity_whole() {
  local asks
  asks=$(kubectl -n cell-system get deployment keycloak -o jsonpath='{.spec.template.spec.containers[0].resources.requests.memory}') || return 0
  [ -z "$asks" ] || identity_asks "$asks" || true
}
# mib_unasked prints how much memory of the first machine is left to ask for,
# at least: Kubernetes leaves out what is over a whole percent. What scans,
# builds and copies asked for is left too, as they go first (priority.yaml): one
# that waits for room takes what the old sign-in lends at once (E-1454).
mib_unasked() {
  local first
  first=$(kubectl get pods -A -o jsonpath='{range .items[?(@.spec.priorityClassName=="cell-background")]}{.metadata.namespace}/{.metadata.name} {end}' 2>/dev/null) || first=""
  kubectl describe node -l node-role.kubernetes.io/control-plane=true 2>/dev/null | awk -v first=" $first" '
    function mib(q) {return q ~ /Gi$/ ? q * 1024 : q ~ /Mi$/ ? q + 0 : q ~ /Ki$/ ? q / 1024 : q ~ /^[0-9]+$/ ? q / 1048576 : 0}
    /^Allocatable:/ {in_all = 1}
    in_all && $1 == "memory:" {all = $2; in_all = 0}
    /^Non-terminated Pods:/ {in_pods = 1}
    /^Allocated resources:/ {in_pods = 0; in_asked = 1}
    in_pods && index(first, " " $1 "/" $2 " ") {left += mib($7)}
    in_asked && $1 == "memory" && match($0, /\([0-9]+%\)/) {used = substr($0, RSTART + 1, RLENGTH - 3); in_asked = 0}
    END {if (mib(all) && used != "") printf "%d\n", (used < 99 ? mib(all) * (99 - used) / 100 : 0) + left; else print 0}'
}
# mib_unused prints how much memory this machine can still give out before it
# starts to stop apps: twice what kubelet_room keeps free (node.sh).
mib_unused() {
  awk '/^MemTotal:/ {all = $2 / 1024} /^MemAvailable:/ {free = $2 / 1024}
    END {keep = all * 0.04; if (keep < 256) keep = 256; if (keep > 1024) keep = 1024; free -= 2 * keep; printf "%d\n", (free > 0 ? free : 0)}' "${MEMINFO:-/proc/meminfo}" 2>/dev/null || echo 0
}

# snapshotter <folder> prints the manifests external-snapshotter has there, as
# kustomize puts them together: from the disk like fetch (downloads.sh), else
# from its git repository, pinned by the commit.
snapshotter() {
  cat "${CELL_DOWNLOADS:-/var/lib/cell/downloads}/$EXTERNAL_SNAPSHOTTER_COMMIT-${1##*/}" 2>/dev/null ||
    kubectl kustomize "https://github.com/kubernetes-csi/external-snapshotter/$1?ref=$EXTERNAL_SNAPSHOTTER_COMMIT"
}

# without_group <API group> takes the kinds of a group out of the manifests on
# stdin.
without_group() { group=$1 perl -0777 -ne 'print join "---\n", grep { !/^  group: \Q$ENV{group}\E$/m } split /^---\n/m'; }

# drop_kinds <kind.group>... takes kinds away that a cell got with a part of
# the platform and that nothing uses: Kubernetes holds the form and the rules
# of every kind in memory for as long as it is there, about 3 MB each (E-1223).
# One with anything of its kind in the cell stays, and so do the others: they
# belong together.
drop_kinds() {
  local kinds used
  kinds=$(kubectl get crd "$@" --ignore-not-found -o name) || return
  [ -n "$kinds" ] || return 0
  kinds=$(sed 's|.*/||' <<<"$kinds")
  used=$(kubectl get "$(paste -sd , - <<<"$kinds")" -A -o name) || return
  # shellcheck disable=SC2086  # one word per kind
  [ -n "$used" ] || kubectl delete crd $kinds --wait=false >/dev/null
}

# longhorn_kept keeps the Longhorn that runs when this release names an older
# one, as the release before does when an update went back: Longhorn refuses
# that way, and its volumes may be in the newer one's form already (E-1052).
longhorn_kept() {
  local runs
  runs=$(kubectl -n longhorn-system get daemonset longhorn-manager --ignore-not-found -o jsonpath='{.spec.template.spec.containers[0].image}')
  runs=${runs##*:v}
  [ -n "$runs" ] && [ "$(printf '%s\n' "$runs" "$LONGHORN_VERSION" | sort -V | tail -n 1)" != "$LONGHORN_VERSION" ] || return 0
  note "Longhorn stays on $runs: it cannot go back to $LONGHORN_VERSION, and works with this release too"
  export LONGHORN_VERSION=$runs
}

# longhorn_alone starts those of Longhorn's helpers once more that still elect
# a leader among one pod: the rule in lean.yaml meets a Deployment only when it
# changes, and Longhorn changes them with its next version (E-1127). Volumes in
# use stay as they are; a new one waits the few seconds.
longhorn_alone() {
  kubectl -n longhorn-system get deployment -o json | python3 -c '
import json, sys
for d in json.load(sys.stdin)["items"]:
    c = d["spec"]["template"]["spec"]["containers"]
    if d["spec"].get("replicas") == 1 and len(c) == 1 and "--leader-election" in c[0].get("args", []): print("deployment/" + d["metadata"]["name"])' |
    xargs -r kubectl -n longhorn-system rollout restart >/dev/null
}

# longhorn_runs <minutes> waits until the machines run this release's
# Longhorn. Its Deployments say nothing during an update: those of the version
# before are ready too, while the job that brings this one may have failed. A
# machine that is away stops no update.
longhorn_runs() {
  local end left="its installation has not begun" why
  end=$(($(date +%s) + $1 * 60))
  while :; do
    # The DaemonSet names this version, and on every machine that is ready it
    # runs. None at all is the moment between the old ones and the new.
    left=$({
      kubectl -n longhorn-system get daemonset longhorn-manager --no-headers -o custom-columns='K:.kind,I:.spec.template.spec.containers[0].image'
      kubectl get nodes --no-headers -o custom-columns='K:.kind,N:.metadata.name,R:.status.conditions[?(@.type=="Ready")].status'
      kubectl -n longhorn-system get pods -l app=longhorn-manager --no-headers -o custom-columns='K:.kind,N:.spec.nodeName,I:.spec.containers[0].image,R:.status.conditions[?(@.type=="Ready")].status'
    } 2>/dev/null | awk -v want=":v$LONGHORN_VERSION" '
      function is(image) { return substr(image, length(image) - length(want) + 1) == want }
      $1 == "DaemonSet" {named = is($2)}
      $1 == "Node" && $3 == "True" {up[$2]}
      $1 == "Pod" && $2 in up {if (is($3) && $4 == "True") on++; else left++}
      END {if (!named) print "its installation has not begun"; else if (left || !on) printf "%d of %d machines run it\n", on, on + left}') || left="the cluster does not answer"
    [ -n "$left" ] || return 0
    progress "Longhorn $LONGHORN_VERSION: $left"
    [ "$(date +%s)" -lt "$end" ] || {
      why=$(kubectl -n kube-system logs job/helm-install-longhorn --tail=3 2>/dev/null | tr '\n' ' ' | cut -c1-300) || why=""
      die "Longhorn, the storage of the apps, did not get to version $LONGHORN_VERSION in $1 minutes: $left.${why:+ Its installation said last: $why}
The volumes are as they were. Look at: kubectl -n kube-system logs job/helm-install-longhorn"
    }
    sleep 3
  done
}

# apps_ready prints the apps that run well now, one a line.
apps_ready() {
  kubectl get apps.cell.internal --ignore-not-found -o jsonpath='{range .items[*]}{.metadata.name} {.status.phase}{"\n"}{end}' |
    awk '$2 == "Ready" {print $1}' | sort
}

# ran_before <release dir> notes the apps that run well before this run
# changes anything and prints the file they are in. An update that goes on
# after a power cut keeps the list of its first run, which waits with the
# release before (E-1052): after a start of the machine the apps are not back
# yet, and what the release broke would pass for what never ran.
ran_before() {
  local file=$CELL_STEP_DIR/ran
  # The list of an update that went back is over.
  rm -f "$1/.ran"
  [ ! -d "$1.old" ] || file=$1.old/.ran
  if [ ! -s "$file" ]; then
    KUBECONFIG=/etc/rancher/k3s/k3s.yaml apps_ready >"$file.new" 2>/dev/null || : >"$file.new"
    mv "$file.new" "$file"
  fi
  echo "$file"
}

# update_start <release dir> prints what cell-update.service runs: update.sh
# of the release, or of the one before while that waits beside it and this
# one's file is empty or broken (E-1052). Without either the unit fails, and
# the cell says that its updates do not run.
update_start() {
  printf "ExecStart=/bin/bash -c '[ -s \"%s\" ] && bash -n \"%s\" && exec bash \"%s\"; exec bash \"%s\"'" \
    "$1/deploy/update.sh" "$1/deploy/update.sh" "$1/deploy/update.sh" "$1.old/deploy/update.sh"
}

# release_works <file> [minutes] says whether the release that was just
# installed does what people need (E-750): the console and the sign-in answer
# at the cell's own address, and every app named in the file, which ran before
# the update, runs again, unless somebody removed or paused it meanwhile. One
# in an update of its own counts as running: that checks the app itself and
# takes it back if need be. It prints what does not after so many minutes (10).
release_works() {
  local end=$(($(date +%s) + ${2:-10} * 60)) host path bad apps
  while :; do
    bad=""
    for host in console auth; do
      path=/
      [ "$host" = console ] || path=/realms/cell/.well-known/openid-configuration
      # The certificate is checked elsewhere: a late renewal is not the release's.
      curl -fsSko /dev/null --max-time 10 --resolve "$host.$CELL_DOMAIN:443:$CELL_INGRESS_IP" "https://$host.$CELL_DOMAIN$path" ||
        bad+="${bad:+, }$host.$CELL_DOMAIN does not answer"
    done
    if apps=$(kubectl get apps.cell.internal --ignore-not-found -o jsonpath='{range .items[*]}{.metadata.name} {.status.phase}{"\n"}{end}'); then
      apps=$(awk 'NR == FNR {was[$1]; next} ($1 in was) && $2 != "Ready" && $2 != "Paused" && $2 != "Updating" && $2 != "Removing" {printf "%s%s", n++ ? ", " : "", $1}' "$1" - <<<"$apps")
      [ -z "$apps" ] || bad+="${bad:+, }these apps ran before and do not now: $apps"
    else
      bad+="${bad:+, }Kubernetes does not answer"
    fi
    [ -n "$bad" ] || return 0
    [ "$(date +%s)" -lt "$end" ] || break
    sleep 5
  done
  echo "$bad"
  return 1
}

# not_ready_why <namespace> [deployment...] prints why services are not
# ready: which of their pods are not and how they stand, which are missing,
# and what the operator, which makes those, failed at last. A cluster that
# does not answer is the reason itself: nothing is known about the pods then.
not_ready_why() {
  local ns=$1 pods missing="" name err=""
  shift
  if ! kubectl get --raw=/readyz >/dev/null 2>&1; then
    printf 'the cluster itself does not answer: the machine is too busy, or k3s has stopped (systemctl status k3s)'
    return 0
  fi
  pods=$(kubectl -n "$ns" get pods --no-headers 2>/dev/null |
    awk -v names="$*" '
      BEGIN {all = !split(names, name, " ")}
      {split($2, r, "/"); mine = all; for (i in name) if (index($1, name[i] "-") == 1) mine = 1}
      mine && $3 != "Completed" && $3 != "Terminating" && r[1] + 0 < r[2] + 0 && n++ < 3 {printf "%s%s is not ready (%s, %d restarts)", s, $1, $3, $4; s = "; "}') || pods=""
  for name in "$@"; do
    kubectl -n "$ns" get deployment "$name" -o name >/dev/null 2>&1 || missing+="${missing:+, }$name"
  done
  if [ -n "$missing" ]; then
    err=$(operator_error)
    missing="not made yet: $missing${err:+ (the operator said last: $err)}"
  fi
  printf '%s' "$pods${pods:+${missing:+; }}$missing"
}

# operator_error [text] prints the operator's last error, or its last one with
# text in it; nothing without one.
operator_error() {
  kubectl -n cell-system logs deploy/cell-operator --tail=500 2>/dev/null |
    sed -nE 's/.*"level":"error".*"error":"(([^"\\]|\\.)*)".*/\1/p' | grep -F -- "${1:-}" | tail -n 1 | sed 's/\\n/; /g; s/\\"/"/g' | cut -c1-400 || true
}

# acme_reason <host> prints why the certificate for <host> is not there
# yet, from its ACME challenge: "invalid: <reason>" once the CA refused it,
# "pending: <reason>" while a check fails; "limit: <reason>" when the CA
# takes no order at all, as it gives out only so many certificates a week for
# one registered domain (E-475). Nothing without a reason.
acme_reason() {
  local out
  out=$(kubectl get orders.acme.cert-manager.io -A --no-headers -o custom-columns=HOST:.spec.dnsNames[0],WHY:.status.reason |
    awk -v host="$1" '($1 == host || $1 == "*." host) && /rateLimited/ {$1 = ""; sub(/^ +/, ""); print "limit: " $0; exit}')
  [ -n "$out" ] || out=$(kubectl get challenge -A --no-headers -o custom-columns=HOST:.spec.dnsName,STATE:.status.state,WHY:.status.reason |
    awk -v host="$1" '$1 == host && $2 != "valid" && $3 != "<none>" {state = $2; $1 = $2 = ""; sub(/^ +/, ""); print state ": " $0; exit}')
  cut -c1-400 <<<"$out"
}

# forget_limited removes the certificates whose order met that limit, so that
# a later run asks anew: cert-manager itself waits an hour after a failure,
# then longer each time, and keeps the old order with its old reason. Their
# ingresses (or the run) bring them back at once.
forget_limited() {
  local ns name
  kubectl get orders.acme.cert-manager.io -A --no-headers -o 'custom-columns=NS:.metadata.namespace,CERT:.metadata.annotations.cert-manager\.io/certificate-name,WHY:.status.reason' |
    awk '/rateLimited/ {print $1, $2}' | sort -u | while read -r ns name; do
    kubectl -n "$ns" delete certificate "$name" --ignore-not-found </dev/null
  done
}

# cert_limit <reason> stops: the CA names the time from which it gives out
# certificates for this domain again.
cert_limit() {
  die "Let's Encrypt gives out no more certificates for this domain now: it allows 50 new ones a week for one registered domain, all its subdomains together. Run the installation again after the time it names:
    $1"
}

# forward_drops lists nftables chains that drop forwarded traffic, other
# than the tables iptables manages (k3s, Docker, ufw): the cell's ingress
# is forwarded, so these can keep the internet out.
forward_drops() {
  local rules
  # Only a hint: without nft, or if it fails (its error goes to the log), none.
  command -v nft >/dev/null || return 0
  rules=$(nft list ruleset) || return 0
  awk <<<"$rules" '
    /^table / {table = $2 " " $3}
    /^[ \t]*chain / {chain = $2; fwd = 0}
    /hook forward/ {fwd = 1}
    fwd && /(^|[ \t;])drop([ \t;]|$)/ && table !~ / (filter|nat|raw|mangle|security)$/ {print "nftables " table ", chain " chain; fwd = 0}'
}

# cert_failed <reason> stops with why the login page has no certificate and
# what the cell needs from the network, or, on a cell with a name from the
# naming service, from that service: the record of the wildcard's check
# (E-604).
cert_failed() {
  local drops here=""
  [ "$CELL_TLS" = acme ] || die "Let's Encrypt gave no certificate for *.$CELL_DOMAIN, the one of all the cell's addresses:
    $1

  It checks a record the naming service writes for the cell. Run the
  installation again: it asks at once. If it stops here again, the naming
  service at ${CELL_NAMES_URL:-its address} does not write the record: tell whoever runs it."
  drops=$(forward_drops) || drops=""
  [ -z "$drops" ] || here=$(printf ' These rules here drop\n  forwarded traffic, and the ingress of the cell is forwarded:\n%s' "$(sed 's/^/    /' <<<"$drops")")
  die "Let's Encrypt could not check auth.$CELL_DOMAIN:
    $1

  The cell needs these ports from the internet to $CELL_INGRESS_IP${CELL_INGRESS_IP6:+ and $CELL_INGRESS_IP6}:
    tcp 80, 443          certificates, console, apps
    udp 3478, tcp 3478   TURN for calls
    udp 49152-49407      TURN relay
    udp 41478            mesh
  Check the provider's firewall and this machine's own.$here

  Then run the installation again: it continues where it stopped."
}

rand() { openssl rand -hex 24; }

# Saved settings that got another name, "OLD=NEW ..." (E-670): one here for
# every Rename(Settings, ...) in internal/format/steps.go; a test compares.
renamed_settings=""

# load_settings exports the settings saved in file $1 that this run does not
# set. An email given to this run without CELL_TLS asks for Let's Encrypt,
# also over a saved self-signed choice from a first run without email. An
# empty setting counts as not set, so a saved router address or second
# domain is cleared with none (E-525).
load_settings() {
  local key value was tls=${CELL_TLS:-} email=${CELL_ACME_EMAIL:-}
  if [ -f "$1" ]; then
    while IFS='=' read -r key value; do
      for was in $renamed_settings; do [ "$key" != "${was%%=*}" ] || key=${was#*=}; done
      [ -n "${!key:-}" ] || export "$key=$value"
    done <"$1"
  fi
  if [ -n "$email" ] && [ -z "$tls" ]; then export CELL_TLS=acme; fi
  for key in CELL_PUBLIC_IP CELL_APPS_DOMAIN; do
    [ "${!key:-}" != none ] || export "$key="
  done
}

# ingress_ip6 settles the cell's IPv6 address (E-435) from the run's or the
# saved CELL_INGRESS_IP6 and the address this run found ($1): unset takes the
# found one, none takes none. An address is found anew on every run, so the
# settings keep only a chosen none (ip6_kept, for save_settings; E-525).
ingress_ip6() {
  ip6_kept=
  [ -n "${CELL_INGRESS_IP6:-}" ] || CELL_INGRESS_IP6=$1
  if [ "$CELL_INGRESS_IP6" = none ]; then CELL_INGRESS_IP6="" ip6_kept=none; fi
  export CELL_INGRESS_IP6
}

# save_settings writes the settings named after file $1 into it, and a
# chosen none for the IPv6 address (ingress_ip6).
save_settings() {
  local file=$1 key
  shift
  {
    for key in "$@"; do printf '%s=%s\n' "$key" "${!key:-}"; done
    [ -z "${ip6_kept:-}" ] || printf 'CELL_INGRESS_IP6=%s\n' "$ip6_kept"
  } >"$file"
}

# The settings an installation without questions may name (E-474), each
# documented in docs/installation.md.
known_settings=" CELL_DOMAIN CELL_APPS_DOMAIN CELL_NAME CELL_NAMES_URL CELL_NAMES_KEY CELL_TLS CELL_ACME_EMAIL CELL_ACME_SERVER
  CELL_STORAGE CELL_INGRESS_IP CELL_INGRESS_IP6 CELL_NODE_IP CELL_PUBLIC_IP CELL_IPV6
  CELL_BACKUP_S3_ENDPOINT CELL_BACKUP_S3_REGION CELL_BACKUP_S3_BUCKET CELL_BACKUP_S3_ACCESS_KEY CELL_BACKUP_S3_SECRET_KEY
  CELL_BACKUP_S3_PRIVATE_NETWORK CELL_BACKUP_PREFIX CELL_BACKUP_PASSWORD CELL_LLM_API_KEY CELL_AGENT_MODEL
  CELL_COMPANY_NAME CELL_LANGUAGE CELL_ADMIN_NAME CELL_ADMIN_EMAIL CELL_MAIL_HOST CELL_MAIL_PORT CELL_MAIL_USERNAME CELL_MAIL_PASSWORD CELL_MAIL_FROM CELL_MAIL_TLS
  CELL_NAMES_ZONE CELL_NAMES_COPIES CELL_NAMES_BLOCKED CELL_NAMES_PORT_CONTROL
  CELL_PLAN_NAME CELL_PLAN_URL CELL_PLAN_BACKUPS CELL_BOOKING_URL CELL_BOOKING_TOKEN CELL_SUPPORT_NAME CELL_SUPPORT_EMAIL CELL_HOSTING CELL_RESULT_URL CELL_RESULT_TOKEN
  CELL_UPDATES CELL_REPO CELL_CONN_LIMIT CELL_DNS01_RESOLVERS CELL_MOVE_IN CELL_NAMES_LABEL CELL_NAMES_DOMAIN CELL_NAMES_TOKEN CELL_RECOVERY_CODE "

# settings_file exports the settings in file $1 that this run does not set
# itself (E-474): one KEY=VALUE per line, a value as it stands or in one pair
# of quotes, lines with # are comments. It is read, never run. It holds
# secrets, so it must be this user's alone; and a key nobody knows is a
# mistyped one, which would otherwise be missed until much later.
settings_file() {
  local line key value n=0 bad=""
  [ -f "$1" ] && [ ! -L "$1" ] || refuse "CELL_SETTINGS_FILE: $1 is no file"
  perl -e '@s = stat $ARGV[0]; exit !($s[4] == $> && !($s[2] & 077))' "$1" ||
    refuse "CELL_SETTINGS_FILE: $1 holds secrets, so only root may own and read it (chown root, chmod 600)"
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1)) line=${line%$'\r'}
    [[ $line =~ ^[[:space:]]*(#|$) ]] && continue
    key=${line%%=*} value=${line#*=}
    if [[ $line != *=* ]] || [[ $known_settings != *[[:space:]]"$key"[[:space:]]* ]]; then
      # Never the line itself: it can hold a secret.
      [[ $key =~ ^CELL_[A-Z0-9_]+$ ]] || key="the text before ="
      bad=${bad:-"line $n: $key is no setting of the installation"}
      continue
    fi
    if [[ $value =~ ^\"(.*)\"$ || $value =~ ^\'(.*)\'$ ]]; then value=${BASH_REMATCH[1]}; fi
    [[ ! $value =~ [[:cntrl:]] ]] || bad=${bad:-"line $n: the value of $key holds control characters"}
    [ -n "${!key:-}" ] || export "$key=$value"
  done <"$1"
  # Last, so that a receiver named in the file hears of it.
  result_url_ok
  [ -z "$bad" ] || refuse "CELL_SETTINGS_FILE, $bad"
}

# email_ok tells whether $1 is a plain mail address.
email_ok() { local re='^[^][:space:]@<>()[",;:\\]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$'; [[ $1 =~ $re ]]; }

# web_address_ok tells whether $1 is an https address; with $2 = private,
# plain http counts too when its host is an address in a private network.
web_address_ok() {
  local re='^(https?)://([A-Za-z0-9.-]+)(:[0-9]+)?(/[^][:space:]"<>\\^`{|}]*)?$'
  [[ $1 =~ $re ]] || return 1
  [ "${BASH_REMATCH[1]}" = https ] || { [ "${2:-}" = private ] && private_ip "${BASH_REMATCH[2]}"; }
}

# result_url_ok checks where the run reports to, before anything is reported:
# a refused address gets neither the report nor the token.
result_url_ok() {
  [ -n "${CELL_RESULT_URL:-}" ] && ! web_address_ok "$CELL_RESULT_URL" private || return 0
  unset CELL_RESULT_URL
  refuse "CELL_RESULT_URL is an https address (plain http only to an address in a private network)"
}

# settings_ok checks the settings of the hosting profile (E-473), the first
# person and the way to them (E-474), before anything changes. The API checks
# the profile again when it reads it (cell.ReadHosting).
settings_ok() {
  local v value
  result_url_ok
  for v in CELL_PLAN_NAME CELL_SUPPORT_NAME CELL_ADMIN_NAME; do
    value=${!v:-}
    [[ $value != *[\<\>[:cntrl:]]* ]] && [ "${#value}" -le 80 ] || refuse "$v is a name of at most 80 characters, without < and >"
  done
  if [ -n "${CELL_PLAN_NAME:-}${CELL_PLAN_URL:-}" ]; then
    [ -n "${CELL_PLAN_NAME:-}" ] && [ -n "${CELL_PLAN_URL:-}" ] || refuse "CELL_PLAN_NAME and CELL_PLAN_URL belong together: who manages the plan, and where"
    web_address_ok "$CELL_PLAN_URL" || refuse "CELL_PLAN_URL is an https address, such as https://example.com/account"
  fi
  if [ -n "${CELL_BOOKING_URL:-}${CELL_BOOKING_TOKEN:-}" ]; then
    [ -n "${CELL_BOOKING_URL:-}" ] && [ -n "${CELL_BOOKING_TOKEN:-}" ] && [ -n "${CELL_PLAN_URL:-}" ] ||
      refuse "CELL_BOOKING_URL, CELL_BOOKING_TOKEN and CELL_PLAN_URL belong together: where the cell asks for one more machine, what it shows there, and where its plan is"
    web_address_ok "$CELL_BOOKING_URL" && [[ $CELL_BOOKING_URL != *\?* ]] || refuse "CELL_BOOKING_URL is an https address, such as https://example.com/api/cell"
    [[ $CELL_BOOKING_TOKEN =~ ^[A-Za-z0-9._~+/=-]{20,}$ ]] || refuse "CELL_BOOKING_TOKEN is a token of at least 20 letters, digits and ._~+/=-"
  fi
  case ${CELL_PLAN_BACKUPS:-} in
    "" | false) ;;
    true) [ -n "${CELL_BACKUP_S3_ENDPOINT:-}" ] && [ -n "${CELL_PLAN_URL:-}" ] || refuse "CELL_PLAN_BACKUPS=true says that the backup target is part of the plan: it needs CELL_BACKUP_S3_* and CELL_PLAN_URL" ;;
    *) refuse "CELL_PLAN_BACKUPS is true (the backup target ends with the plan) or false" ;;
  esac
  case ${CELL_LANGUAGE:-} in
    "" | en | de) ;;
    *) refuse "CELL_LANGUAGE is en (English) or de (German), the language the company reads" ;;
  esac
  case ${CELL_UPDATES:-} in
    "" | early | default) ;;
    *) refuse "CELL_UPDATES is early (this cell takes the platform's new releases before the others) or default" ;;
  esac
  case ${CELL_HOSTING:-} in
    "") ;;
    none) [ -z "${CELL_PLAN_NAME:-}${CELL_PLAN_URL:-}${CELL_BOOKING_URL:-}${CELL_SUPPORT_EMAIL:-}" ] || refuse "CELL_HOSTING=none takes the hosting profile away: leave out CELL_PLAN_*, CELL_BOOKING_* and CELL_SUPPORT_*" ;;
    *) refuse "CELL_HOSTING is none, to hand a hosted cell over, or not set" ;;
  esac
  if [ -n "${CELL_MOVE_IN:-}" ]; then
    [[ $CELL_MOVE_IN =~ ^[a-z0-9][a-z0-9.-]{0,120}$ ]] && [[ $CELL_MOVE_IN != *..* ]] ||
      refuse "CELL_MOVE_IN is newest, for the final export of the same domain, or the name of an export's folder"
    [ -n "${CELL_BACKUP_S3_ENDPOINT:-}${CELL_RECOVERY_CODE:-}" ] || [ -f /etc/cell/install.env ] || refuse "CELL_MOVE_IN needs CELL_BACKUP_S3_*: the backup target that holds the export"
  fi
  [ -z "${CELL_SUPPORT_EMAIL:-}" ] || email_ok "$CELL_SUPPORT_EMAIL" || refuse "CELL_SUPPORT_EMAIL is a plain mail address, such as support@example.com"
  [ -z "${CELL_SUPPORT_NAME:-}" ] || [ -n "${CELL_SUPPORT_EMAIL:-}" ] || refuse "CELL_SUPPORT_NAME needs CELL_SUPPORT_EMAIL, the address that gets the invite"
  if [ -n "${CELL_MAIL_HOST:-}${CELL_MAIL_PORT:-}${CELL_MAIL_USERNAME:-}${CELL_MAIL_PASSWORD:-}${CELL_MAIL_FROM:-}${CELL_MAIL_TLS:-}" ]; then
    [[ ${CELL_MAIL_HOST:-} =~ ^[A-Za-z0-9.-]+$ ]] || refuse "CELL_MAIL_HOST is the name of the mail server the cell sends through"
    email_ok "${CELL_MAIL_FROM:-}" || refuse "CELL_MAIL_FROM is the address the cell's mails come from, such as cell@example.com"
    [ -n "${CELL_MAIL_USERNAME:-}" ] && [ -n "${CELL_MAIL_PASSWORD:-}" ] || [ -z "${CELL_MAIL_USERNAME:-}${CELL_MAIL_PASSWORD:-}" ] ||
      refuse "CELL_MAIL_USERNAME and CELL_MAIL_PASSWORD belong together"
    # 465 speaks TLS from the start, every other port turns it on (STARTTLS).
    [ -n "${CELL_MAIL_TLS:-}" ] || { [ "${CELL_MAIL_PORT:-}" = 465 ] && CELL_MAIL_TLS=true || CELL_MAIL_TLS=false; }
    case $CELL_MAIL_TLS in true) : "${CELL_MAIL_PORT:=465}" ;; false) : "${CELL_MAIL_PORT:=587}" ;; *) refuse "CELL_MAIL_TLS is true (TLS from the start, port 465) or false (STARTTLS)" ;; esac
    [[ $CELL_MAIL_PORT =~ ^[0-9]{1,5}$ ]] && [ "$CELL_MAIL_PORT" -ge 1 ] && [ "$CELL_MAIL_PORT" -le 65535 ] || refuse "CELL_MAIL_PORT is a port, 1 to 65535"
    export CELL_MAIL_PORT CELL_MAIL_TLS
  fi
  if [ -n "${CELL_ADMIN_EMAIL:-}" ]; then
    email_ok "$CELL_ADMIN_EMAIL" || refuse "CELL_ADMIN_EMAIL is a plain mail address, such as anna@example.com"
    # A new cell has no other way to reach them: many providers block port 25.
    [ -n "${CELL_MAIL_HOST:-}" ] || [ -f /etc/cell/install.env ] || refuse "CELL_ADMIN_EMAIL needs CELL_MAIL_HOST: the mail server the invite goes out through"
    # One account cannot be both: support stays locked until an admin lets it in.
    [ "$(tr '[:upper:]' '[:lower:]' <<<"$CELL_ADMIN_EMAIL")" != "$(tr '[:upper:]' '[:lower:]' <<<"${CELL_SUPPORT_EMAIL:-}")" ] ||
      refuse "CELL_ADMIN_EMAIL and CELL_SUPPORT_EMAIL are two people, each with an address of their own"
  elif [ -n "${CELL_ADMIN_NAME:-}" ]; then refuse "CELL_ADMIN_NAME needs CELL_ADMIN_EMAIL, the address that gets the invite"; fi
  # Nobody sees the key this run would make, and without it no backup comes back.
  [ -z "${CELL_SETTINGS_FILE:-}" ] || [ -z "${CELL_BACKUP_S3_ENDPOINT:-}" ] || [ -n "${CELL_BACKUP_PASSWORD:-}" ] || [ -f /etc/cell/install.env ] ||
    refuse "CELL_BACKUP_S3_* needs CELL_BACKUP_PASSWORD here: the key that encrypts the backups. Keep it outside the cell, a restore into a new cell needs it"
}

# mail_ok logs in to the mail server of the settings and has it take the
# sender and the first person's address, without sending anything: a wrong
# one shows now, not after everything is installed. As cell.Mail.Dial does,
# only over TLS. The settings come from the environment.
mail_ok() {
  local out
  out=$(python3 - 2>&1 <<'PY'
import os, smtplib, ssl, sys
env = os.environ.get
host, port, sender = env("CELL_MAIL_HOST"), int(env("CELL_MAIL_PORT")), env("CELL_MAIL_FROM")
tls, name = ssl.create_default_context(), sender.split("@")[1]
def no(what, e):
    code, text = getattr(e, "smtp_code", None), getattr(e, "smtp_error", b"")
    # 4xx is for now; 5xx stays until a setting changes.
    print(what + ": " + ((str(code) + " " + text.decode("utf-8", "replace")) if code else str(e)))
    sys.exit(2 if code and code >= 500 else 1)
try:
    if env("CELL_MAIL_TLS") == "true":
        s = smtplib.SMTP_SSL(host, port, local_hostname=name, timeout=20, context=tls)
    else:
        s = smtplib.SMTP(host, port, local_hostname=name, timeout=20)
        s.starttls(context=tls)
    if env("CELL_MAIL_USERNAME"):
        s.login(env("CELL_MAIL_USERNAME"), env("CELL_MAIL_PASSWORD"))
    code, text = s.mail(sender)
    if code != 250: no("it refuses the sender " + sender, smtplib.SMTPResponseException(code, text))
    if env("CELL_ADMIN_EMAIL"):
        code, text = s.rcpt(env("CELL_ADMIN_EMAIL"))
        if code not in (250, 251): no("it refuses the address " + env("CELL_ADMIN_EMAIL"), smtplib.SMTPResponseException(code, text))
    s.quit()
except smtplib.SMTPAuthenticationError as e: no("it refuses the login", e)
except smtplib.SMTPNotSupportedError as e:
    print("it offers no TLS or no login (" + str(e) + ")")
    sys.exit(2)
except ssl.SSLCertVerificationError as e:
    print("its certificate is not valid for " + host + " (" + e.verify_message + ")")
    sys.exit(2)
except (OSError, smtplib.SMTPException) as e: no("no answer", e)
PY
  ) && return 0
  case $? in
    2) refuse "the mail server $CELL_MAIL_HOST:$CELL_MAIL_PORT does not work (CELL_MAIL_*): $out" ;;
    *) die "the mail server $CELL_MAIL_HOST:$CELL_MAIL_PORT does not work (CELL_MAIL_*): $out" ;;
  esac
}

# config_manifest prints ConfigMap $2 in namespace $1 with KEY=VALUE pairs.
config_manifest() {
  local kv
  printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: %s\n  namespace: %s\ndata:\n' "$2" "$1"
  shift 2
  for kv in "$@"; do printf '  %s: %s\n' "${kv%%=*}" "$(json "${kv#*=}")"; done
}

# older <a> <b>: whether release a came before b.
older() { [ "$1" != "$2" ] && [ "$(printf '%s\n' "$1" "$2" | sort -V | head -n 1)" = "$1" ]; }
# way <releases> <version> <from> prints the release a cell that runs from
# takes next on its way to version: that one, or an earlier one when its own is
# too old for one step, since Longhorn and Kubernetes refuse to skip a version
# (E-1067). The release says so itself, in cell-<version>.from: the oldest one
# that may go there, and the one an older cell takes first. It fails without
# an answer.
way() {
  local v=$2 c rc oldest first re='^v[0-9]+\.[0-9]+\.[0-9]+$'
  while [[ $3 =~ $re && $v =~ $re ]] && older "$3" "$v"; do
    rc=0 oldest="" first=""
    c=$(curl -fsSL --max-time 30 "$1/download/$v/cell-$v.from" 2>/dev/null) || rc=$?
    case $rc in 0) read -r oldest first <<<"$c" || true ;; 22) ;; *) return 1 ;; esac
    [[ $oldest =~ $re && $first =~ $re ]] && older "$3" "$oldest" && older "$first" "$v" || break
    v=$first
  done
  echo "$v"
}

# config_value prints one key of a ConfigMap; nothing without it.
config_value() { kubectl -n "$1" get configmap "$2" --ignore-not-found -o "jsonpath={.data.$3}"; }

# keep_config makes ConfigMap $1 in cell-system without data unless it is
# there: the API may change it, not create it, so without it the first thing
# someone saves fails.
keep_config() {
  kubectl -n cell-system get configmap "$1" >/dev/null 2>&1 || kubectl -n cell-system create configmap "$1" >/dev/null
}

# company makes the place for what the cell knows of its company and fills
# in its name (E-544) and its language (E-1130) from CELL_COMPANY_NAME and
# CELL_LANGUAGE, each while nobody decided on it: what an admin set in the
# console stays, an emptied name too.
company() {
  local has pair
  keep_config cell-company
  has=$(kubectl -n cell-system get configmap cell-company -o 'jsonpath={.data}')
  for pair in name="${CELL_COMPANY_NAME:-}" language="${CELL_LANGUAGE:-}"; do
    [ -n "${pair#*=}" ] && [[ $has != *"\"${pair%%=*}\":"* ]] || continue
    kubectl -n cell-system patch configmap cell-company --type merge -p "{\"data\": {\"${pair%%=*}\": $(json "${pair#*=}")}}" >/dev/null
  done
}

# invite_first asks the API to make the first person of the settings an
# admin and to mail them the invite (E-474), and waits until it went out. It
# declares them in ConfigMap cell-first-admin; the API writes there how it
# went, with the time of the request it answers. CELL_INVITED is what the
# run's result says of it, never the link.
invite_first() {
  local asked error deadline=$((SECONDS + ${INVITE_WAIT:-300}))
  asked=$(date -u +%FT%TZ)
  config_manifest cell-system cell-first-admin email="$CELL_ADMIN_EMAIL" name="${CELL_ADMIN_NAME:-}" asked="$asked" |
    kubectl apply -f - >/dev/null
  until [ "$(config_value cell-system cell-first-admin answered)" = "$asked" ]; do
    if [ "$SECONDS" -ge "$deadline" ]; then
      error=$(config_value cell-system cell-first-admin error)
      die "the cell runs, but the invite to $CELL_ADMIN_EMAIL did not go out: ${error:-the platform API did not answer}"
    fi
    sleep "${RETRY_DELAY:-5}"
  done
  if [ "$(config_value cell-system cell-first-admin done)" = true ]; then
    note "no invite needed: they signed in already"
    return 0
  fi
  CELL_INVITED="{\"email\": $(json "$CELL_ADMIN_EMAIL"), \"username\": $(json "$(config_value cell-system cell-first-admin username)"), \"expiresAt\": $(json "$(config_value cell-system cell-first-admin expires)")}"
  export CELL_INVITED
}

# move_in asks the API to bring in the export CELL_MOVE_IN names (E-650) and
# waits until its people are here: the first person is then invited to the
# account their apps know. The apps and their data go on coming in after the
# installation. CELL_MOVED is what the run's result says of it.
move_in() {
  local asked error deadline=$((SECONDS + ${MOVE_WAIT:-600}))
  # A later run with the same settings asks for nothing a second time.
  if [ "$(config_value cell-system cell-move-in export)" = "$CELL_MOVE_IN" ] && [ -n "$(config_value cell-system cell-move-in people)" ]; then return 0; fi
  asked=$(date -u +%FT%TZ)
  config_manifest cell-system cell-move-in export="$CELL_MOVE_IN" asked="$asked" | kubectl apply -f - >/dev/null
  until [ "$(config_value cell-system cell-move-in people)" = "$asked" ]; do
    error=$(config_value cell-system cell-move-in error)
    [ -z "$error" ] || progress "$error"
    if [ "$SECONDS" -ge "$deadline" ]; then
      die "the cell runs, but the export did not come in, so nobody is invited yet: ${error:-the platform API did not answer}"
    fi
    sleep "${RETRY_DELAY:-5}"
  done
  CELL_MOVED="{\"folder\": $(json "$(config_value cell-system cell-move-in folder)")}"
  export CELL_MOVED
}

# names_moved keeps the name a cell brings along from its old server (E-651):
# the lines of its names.env, given as settings. $1 is the file.
names_moved() {
  [ -n "${CELL_NAMES_LABEL:-}${CELL_NAMES_DOMAIN:-}${CELL_NAMES_TOKEN:-}" ] && [ ! -f "$1" ] || return 0
  # A later run sources the file as root: only checked values.
  web_address_ok "${CELL_NAMES_URL:-}" && [[ $CELL_NAMES_URL =~ ^[A-Za-z0-9.:/-]+$ ]] && [[ ${CELL_NAMES_LABEL:-} =~ ^[a-z0-9-]+$ ]] &&
    [[ ${CELL_NAMES_DOMAIN:-} =~ ^[a-z0-9.-]+$ ]] && [[ ${CELL_NAMES_TOKEN:-} =~ ^[0-9a-f]{64}$ ]] ||
    refuse "the name to take over needs all lines of the old cell's names.env: CELL_NAMES_URL, CELL_NAMES_LABEL, CELL_NAMES_DOMAIN and CELL_NAMES_TOKEN"
  [ -z "${CELL_DOMAIN:-}${CELL_NAME:-}" ] || refuse "CELL_NAMES_TOKEN brings the cell's name along: leave out CELL_DOMAIN and CELL_NAME"
  mkdir -p "$(dirname "$1")"
  (umask 077 && printf 'CELL_NAMES_%s\n' "URL=$CELL_NAMES_URL" "LABEL=$CELL_NAMES_LABEL" "DOMAIN=$CELL_NAMES_DOMAIN" "TOKEN=$CELL_NAMES_TOKEN" >"$1.new") && mv "$1.new" "$1"
}

# still_hosts prints what a host may have left on a cell it hands over,
# beyond the profile (E-651): only the company knows whose each one is.
still_hosts() {
  local keys=0 where host
  [ ! -f "$1" ] || keys=$(grep -cE '^[^#]*(ssh-|ecdsa-|sk-)' "$1") || keys=0
  [ "$keys" = 0 ] || echo "SSH keys that open this machine: $keys in $1"
  where=$(secret_value cell-system backup-target root) || where=""
  [ -z "$where" ] || echo "Backup target: $where. If it is the host's, set your own in the console under Backups"
  host=$(secret_value cell-system cell-mail host) || host=""
  [ -z "$host" ] || echo "Mail server the cell sends through: $host. If the login is the host's, set your own in the console under Mail"
}

# What the code on an emergency sheet may set (E-905): where the lost cell was
# reached, where its backups lie, in any kind of place, and the key that opens
# them. CELL_TARGET_* are the values of Secret backup-target in base64.
recovery_settings=" CELL_DOMAIN CELL_APPS_DOMAIN CELL_TLS CELL_ACME_EMAIL CELL_NAMES_URL CELL_NAMES_LABEL CELL_NAMES_DOMAIN CELL_NAMES_TOKEN
  CELL_BACKUP_PASSWORD CELL_TARGET_CONF CELL_TARGET_ROOT CELL_TARGET_PREFIX CELL_TARGET_HOST_KEYS CELL_TARGET_KEY CELL_LOST_ADDRESS "

# recovery_open writes what the recovery code $1 says into file $2, root's
# alone: KEY=VALUE lines, gzipped, in base64 for URLs. It returns 1 when that
# is no whole code. Spaces and line breaks a mail or a printer put in do not
# matter. Lines this release does not know are left out: a sheet lies in a
# safe for years, and a newer or older cell made it.
recovery_open() {
  local text line key out=""
  text=$(printf '%s' "$1" | tr -d '[:space:]' | tr -- '-_' '+/' | base64 -d 2>/dev/null | gzip -dc 2>/dev/null) || return 1
  while IFS= read -r line; do
    key=${line%%=*}
    [[ $line == *=* && $recovery_settings == *[[:space:]]"$key"[[:space:]]* ]] || continue
    [[ ! ${line#*=} =~ [[:cntrl:]] ]] || return 1
    out+=$line$'\n'
  done <<<"$text"
  # Without these three nothing comes back.
  [[ $out =~ CELL_(NAMES_)?DOMAIN=[a-z0-9] && $out == *CELL_BACKUP_PASSWORD=?* && $out == *CELL_TARGET_CONF=?* ]] || return 1
  mkdir -p "$(dirname "$2")"
  (umask 077 && printf '%s' "$out" >"$2.new") && mv "$2.new" "$2"
}

# recovery_load exports what file $1 (recovery_open) says, unless this run
# sets it itself, and asks for the lost cell's apps to come in.
recovery_load() {
  local line key
  while IFS= read -r line; do
    key=${line%%=*}
    [ -n "${!key:-}" ] || export "$key=${line#*=}"
  done <"$1"
  export CELL_MOVE_IN=${CELL_MOVE_IN:-backups}
}

# lost_cell_answers tells whether the lost cell still answers at address $1:
# two cells that write into the same backups would ruin them.
lost_cell_answers() {
  [ -n "$1" ] && [ "$1" != "$CELL_INGRESS_IP" ] && [ "$1" != "${CELL_PUBLIC_IP:-}" ] || return 1
  [ "$(curl -sk --max-time 10 --resolve "api.$CELL_DOMAIN:443:$1" "https://api.$CELL_DOMAIN/healthz" 2>/dev/null)" = ok ]
}

# target_value prints the setting CELL_TARGET_$1 as the lost cell's Secret
# held it, with an x at the end: $(...) would take a key's last line break.
target_value() {
  local name=CELL_TARGET_$1
  printf '%s' "${!name:-}" | base64 -d && printf x
}

# domain_of prints the domain somebody meant: how it was copied from a browser
# or a DNS page does not matter, nor capitals or an umlaut. Nothing if it is
# none.
domain_of() {
  local d=$1 ascii
  d=${d//[[:space:]]/} d=${d#*://} d=${d%%/*} d=${d%%:*} d=${d#\*.} d=${d%.}
  if [[ $d == *[!a-zA-Z0-9.-]* ]] && [ "${#d}" -le 253 ]; then
    ascii=$(DOMAIN=$d python3 -c 'import os; print(os.fsencode(os.environ["DOMAIN"]).decode("utf-8").lower().encode("idna").decode())' 2>/dev/null) || ascii=""
    d=$ascii
  fi
  d=$(printf '%s' "$d" | tr '[:upper:]' '[:lower:]')
  ! domain_ok "$d" || printf '%s' "$d"
}
domain_ok() { local re='^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.[a-z][a-z0-9-]*[a-z0-9]$'; [ "${#1}" -le 200 ] && [[ $1 =~ $re ]]; }

# home_name tells whether a domain is one of those kept free for networks of
# one's own (RFC 2606, 6761, 8375 and ICANN's .internal): no authority gives a
# certificate for it.
home_name() { case $1 in *.test | *.internal | *.local | *.lan | *.localhost | *.home.arpa | *.invalid | *.example) ;; *) return 1 ;; esac; }

# dns_look asks where the cell's names point: got and got6. Each time with a
# name nobody asked for before: a resolver keeps for hours that one was not
# there, and the record would seem to be missing long after it was set.
dns_look() {
  local name=cell-$RANDOM$RANDOM.$CELL_DOMAIN all
  all=$(getent ahosts "$name") || all=""
  # A proxy answers with several, in another order each time.
  got=$(awk '$1 !~ /:/ {print $1}' <<<"$all" | sort -u)
  if grep -qxF "$CELL_INGRESS_IP" <<<"$got"; then got=$CELL_INGRESS_IP; else got=${got%%$'\n'*}; fi
  got6=$(awk '$1 ~ /:/ && $1 !~ /^::ffff:/ {print $1}' <<<"$all" | sort -u | head -n 1)
}

# dns_zone finds out who answers for the domain: zone, the part of it that has
# servers of its own, and where, the place its owner changes records, when it
# is one many use. Only names and addresses to show; nothing depends on them.
dns_zone() {
  local d=$CELL_DOMAIN ns=""
  zone="" where=""
  command -v resolvectl >/dev/null || return 0
  while [[ $d == *.* ]]; do
    ns=$(timeout 5 resolvectl query --legend=no -t NS "$d" 2>/dev/null | awk '$2 == "IN" && $3 == "NS" {print tolower($4); exit}') || ns=""
    if [ -n "$ns" ]; then zone=$d; break; fi
    d=${d#*.}
  done
  case ${ns%.} in
    *.ns.cloudflare.com) where="Cloudflare: https://dash.cloudflare.com" ;;
    *.ns.hetzner.com | *.ns.hetzner.de) where="Hetzner: https://console.hetzner.com" ;;
    *.ui-dns.com | *.ui-dns.de | *.ui-dns.org | *.ui-dns.biz) where="IONOS: https://my.ionos.com" ;;
    *.rzone.de) where="STRATO: https://www.strato.de/apps/CustomerService" ;;
    *.kasserver.com) where="ALL-INKL: https://kas.all-inkl.com" ;;
    *.netcup.net) where="netcup: https://www.customercontrolpanel.de" ;;
    *.inwx.*) where="INWX: https://www.inwx.de" ;;
    *.domaincontrol.com) where="GoDaddy: https://dcc.godaddy.com" ;;
    *.registrar-servers.com) where="Namecheap: https://ap.www.namecheap.com" ;;
    *.gandi.net) where="Gandi: https://admin.gandi.net" ;;
    *.ovh.net | *.ovh.ca) where="OVHcloud: https://www.ovh.com/manager" ;;
    *.awsdns-*) where="AWS Route 53: https://console.aws.amazon.com/route53" ;;
    # One we do not know may ask for the whole name, or be none of theirs: the
    # servers of co.uk answer for a domain whose own did not.
    *) zone="" ;;
  esac
}

# dns_wrong says what about the records keeps the certificates away: none,
# old (they still lead to the lost server), other (to another server) or six
# (only the IPv6 one does). Let's Encrypt asks for each host of the cell, and
# over IPv6 first where there is an AAAA record (E-435). Behind a router the
# cell's own address is a private one, and any other may be right.
dns_wrong() {
  local own=""
  private_ip "$CELL_INGRESS_IP" || own=1
  if [ -z "$got" ]; then echo none
  elif [ "$got" = "$CELL_INGRESS_IP" ]; then
    [ -z "$got6" ] || [ "$got6" = "$CELL_INGRESS_IP6" ] || echo six
  elif [ "$got" = "${CELL_PUBLIC_IP:-}" ]; then :
  elif [ -n "$own" ] && [ "$got" = "${CELL_LOST_ADDRESS:-}" ]; then echo old
  elif [ -n "$own" ]; then echo other; fi
}

# dns_keeper finds the zone the cell's domain lies in and keeper, the domain of
# the name servers that answer for it: a hint at the company it is kept at,
# without a list of companies (E-1870).
dns_keeper() {
  local d=${CELL_DOMAIN#\*.} ns=""
  zone="" keeper=""
  command -v resolvectl >/dev/null || return 0
  while [[ $d == *.* ]]; do
    ns=$(timeout 5 resolvectl query --legend=no -t NS "$d" 2>/dev/null | awk '$2 == "IN" && $3 == "NS" {print tolower($4); exit}') || ns=""
    if [ -n "$ns" ]; then break; fi
    d=${d#*.}
  done
  # The servers of a whole ending such as co.uk are nobody's company.
  case ${ns%.} in "" | *.nic.* | *.gtld-servers.net | *.denic.de) return 0 ;; esac
  zone=$d keeper=$(awk -F. '{n = $NF ~ /^..$/ && $(NF-1) ~ /^(co|com|net|org)$/ ? 3 : 2; k = $NF; for (i = 1; i < n && i < NF; i++) k = $(NF-i) "." k; print k}' <<<"${ns%.}")
}

# dns_help <why|where|find|whole|keeper|question> prints one text on the record
# the cell's domain needs, for whoever never set one, wherever their domain is
# (E-1870). The console and the agents say the same (internal/elsewhere, whose
# test holds them together). question is for any AI and holds no secret.
dns_help() { # <which> [address]
  local to=${2:-$(told "the public address")} at=${zone:-$CELL_DOMAIN}
  case $1 in
    why) told "A browser only knows the name. The internet has to tell it which server that is, like a phone book tells a number. One entry with a star does it for every app at once." ;;
    where) told "Where you manage your domain. That is mostly where you bought it; the yearly bill for the domain names the company." ;;
    find) told "Open your domain there, then its DNS settings. You see a list of entries with a type, a name and a value. Add one, and leave the others as they are." ;;
    whole) told "If the form does not add $at by itself, enter the whole name: *.$CELL_DOMAIN" ;;
    keeper) [ -z "${keeper:-}" ] || told "The name servers of $zone belong to $keeper." ;;
    question)
      told "I am installing my company's software on a server of my own and have never changed a DNS entry. My domain is $at."
      echo
      told "It needs this entry: type A, name *.$CELL_DOMAIN, value $to."
      echo
      [ -z "${keeper:-}" ] || { dns_help keeper; echo; }
      told "First ask me at which company I manage the domain. Then lead me there one click at a time and wait for my answer each time. If something looks different, ask me what I see. Never ask me for a password."
      ;;
  esac
  echo
}

# dns_points waits until the cell's names lead here (E-1640). At the terminal it
# shows the record to set, and goes on by itself once it is there. Without one
# it waits a while: whoever starts machines by program knows the address only
# once the machine is there (E-474). An update does not wait: its cell runs.
# A proxy or a router in front answers with its own address, so a person may go
# on with another one; without a person it goes on by itself.
dns_points() {
  local got="" got6="" zone="" where="" wrong="" shown="" wait=0 end key sub to
  # The address the record needs. Behind a hoster's or an office's router the
  # server does not know its public one; the person does.
  to=${CELL_PUBLIC_IP:-$CELL_INGRESS_IP}
  ! private_ip "$to" || to=""
  dns_look
  wrong=$(dns_wrong)
  if [ "$action" = Installing ]; then
    if [ -n "$asks" ] || [ -f "$recovery" ]; then wait=3600; else wait=900; fi
  fi
  end=$((SECONDS + wait))
  while [ -n "$wrong" ] && [ "$SECONDS" -lt "$end" ]; do
    [ -n "$asks" ] || [ "$wrong" = none ] || [ "$wrong" = old ] || break
    if [ -n "$asks" ] && [ "$wrong $got $got6" != "$shown" ]; then
      if [ -z "$shown" ]; then dns_zone; else above ""; fi
      shown="$wrong $got $got6"
      # A provider's page asks for the name without the domain it is about.
      sub="*.$CELL_DOMAIN"
      [ -z "$zone" ] || sub=${sub%."$zone"}
      case $wrong in
        none) above "Add this at your domain provider:" ;;
        old) above "Your domain still leads to the lost server ($got). Change this at your domain provider:" ;;
        other) above "Your domain leads to another server ($got). Change this at your domain provider:" ;;
        six) if [ -n "$CELL_INGRESS_IP6" ]; then above "The AAAA record leads to another server ($got6). Change this at your domain provider:"
          else above "The AAAA record leads to another server ($got6). Delete it at your domain provider."; fi ;;
      esac
      above ""
      ui_locked dns_table "$wrong" "$sub" "${to:-$(told "the public address")}"
      if [ -z "$to" ] && [ "$wrong" != six ]; then
        above "This server only knows its private address ($CELL_INGRESS_IP). Your hoster shows the public one. Behind a router, take the router's and forward ports 80 and 443 to this server."
        above ""
      fi
      if [ -n "$where" ]; then above "$zone is managed at $where"; above ""; fi
      if [ "$wrong" = other ]; then above "A proxy or a router with this address in front of the server? Press Enter to go on."; above ""; fi
    fi
    if [ -n "$asks" ]; then progress "waiting for the record"; fi
    [ -n "$asks" ] || [ -n "$shown" ] || note "waiting for the record: point *.$CELL_DOMAIN (A) to ${to:-the public address of this server} at the domain provider; now: ${got:-none}"
    shown=${shown:-1}
    if [ -n "$asks" ]; then
      local rc=0
      read -rst 5 key || rc=$?
      [ "$rc" != 0 ] || [ "$wrong" != other ] || break
      # Not the 5 seconds: the terminal is gone, and whoever comes back starts anew.
      [ "$rc" = 0 ] || [ "$rc" -gt 128 ] || exit 130
    else sleep 15; fi
    dns_look
    wrong=$(dns_wrong)
  done
  progress ""
  case $wrong in
    none)
      [ -n "$to" ] || die "*.$CELL_DOMAIN leads nowhere yet. Add the record *.$CELL_DOMAIN A with the public address of this server at your domain provider and run this again."
      die "*.$CELL_DOMAIN leads nowhere yet. Add the record *.$CELL_DOMAIN A $to at your domain provider and run this again." ;;
    old) die "*.$CELL_DOMAIN still leads to the lost server ($got). Change the record to $CELL_INGRESS_IP at your domain provider and run this again: it remembers your code." ;;
    six)
      [ -z "$CELL_INGRESS_IP6" ] || die "*.$CELL_DOMAIN AAAA leads to $got6, not to this server. Change it to $CELL_INGRESS_IP6, or delete it, at your domain provider and run this again."
      die "*.$CELL_DOMAIN AAAA leads to $got6, not to this server. Delete it at your domain provider and run this again." ;;
  esac
  # Only a router that forwards the apps' ports too may be the address apps
  # announce (E-214).
  if [ "$got" != "$CELL_INGRESS_IP" ] && [ "$got" != "${CELL_PUBLIC_IP:-}" ]; then
    note "*.$CELL_DOMAIN leads to $got, which has to forward ports 80 and 443 here. A router that forwards the apps' ports too? Run this again with CELL_PUBLIC_IP=$got"
    [ -z "$got6" ] || [ "$got6" = "$CELL_INGRESS_IP6" ] || note "Its AAAA record leads to $got6, which has to do the same."
  fi
}

# dns_table <what is wrong> <name> <address> prints the records as a provider's page has
# its fields.
dns_table() {
  local w=$((${#2} > 6 ? ${#2} + 3 : 9)) type
  ui '%s    %s%-7s %-*s%s%s\n' "$ui_cl" "$ui_dim" "$(told Type)" "$w" Name "$(told Value)" "$ui_off"
  for type in A AAAA; do
    case $type in A) [ "$1" != six ] || continue ;; *) [ -n "$CELL_INGRESS_IP6" ] || continue; set -- "$1" "$2" "$CELL_INGRESS_IP6" ;; esac
    ui '%s    %s%-7s %-*s%s%s\n' "$ui_cl" "$ui_bold" "$type" "$w" "$2" "$3" "$ui_off"
  done
  ui '%s\n' "$ui_cl"
}

# ui_shown: what ui prints goes to a terminal, so to a person.
ui_shown() { [ -t "$ui_fd" ]; }

# show_once prints a password from a secret on the terminal (never into the
# log) as "label value", with a note below, once: the marker file stops
# later prints. Output that is no terminal ends up in a log (cloud-init's,
# the machine's serial console): there it names the command that shows the
# password instead (E-474). Returns 2 if there is none, 1 if it could not be
# read; only a shown password sets the marker.
# Usage: show_once <marker> <label> <namespace> <secret> <key> [note]
show_once() {
  local v
  [ ! -f "$1" ] || return 0
  v=$(secret_value "$3" "$4" "$5") || return 1
  [ -n "$v" ] || return 2
  if ! ui_shown; then
    ui '  %-11s %s\n' "$2" "not shown, as this output may be kept. On this machine: sudo k3s kubectl -n $3 get secret $4 -o jsonpath='{.data.$5}' | base64 -d"
    return 0
  fi
  ui '  %s%s%s%s\n' "$(ui_pad "$(told "$2")" 12)" "$ui_bold" "$v" "$ui_off"
  [ -z "${6:-}" ] || ui '              %s%s%s\n' "$ui_dim" "$(told "$6")" "$ui_off"
  touch "$1"
}

# first_link shows the link with which the first person makes an account of
# their own (E-681): a new one on every run somebody sees, until someone runs
# the cell in their own name and the API removes its Secret. Like a password it
# never goes into output that may be kept (E-474); a run that shows none, such
# as an update by itself, leaves one that still works, as somebody may have it
# (E-1484). A cell that ever had a link says
# nothing of the built-in admin any more, so $1, the marker of its shown
# password, is set. Returns 2 if there is no link, 1 if it could not be read.
# Usage: first_link <marker>
first_link() {
  local token made link old born
  token=$(secret_value cell-system cell-first-link token) || return 1
  [ -n "$token" ] || return 2
  made=$(secret_value cell-system cell-first-link username) || return 1
  old=$(secret_value cell-system cell-first-link link) || return 1
  born=$(kubectl -n cell-system get secret cell-first-link -o 'jsonpath={.metadata.creationTimestamp}') || return 1
  link="https://console.$CELL_DOMAIN/welcome#"
  if ui_shown || [[ $old != "$link"* ]] || link_over "$born"; then
    token=$(link_token)
    kubectl -n cell-system delete secret cell-first-link >/dev/null || return 1
    ensure_secret cell-system cell-first-link Opaque token="$token" link="$link$token" ${made:+username="$made"} || return 1
  fi
  touch "$1"
  if ! ui_shown; then
    ui '  %-11s %s\n' "Your link" "not shown, as this output may be kept. On this machine: sudo k3s kubectl -n cell-system get secret cell-first-link -o jsonpath='{.data.link}' | base64 -d"
    return 0
  fi
  # On a line of its own from the edge: it is copied, or clicked, as a whole.
  ui '  %s\n\n  %s%s%s\n\n' "$(told "Open this link and create your account:")" "$ui_bold" "$link$token" "$ui_off"
  ui '  %s%s%s\n\n' "$ui_dim" "$(told "It works for 7 days. Whoever opens it first runs the cell.")" "$ui_off"
}

# link_token makes what the link holds: 192 bits like rand, in 32 characters
# instead of 48, so that the whole link fits on a line of a terminal.
link_token() { openssl rand -base64 24 | tr '+/' '-_'; }

# link_over tells whether a first link made at $1 (RFC 3339, UTC) is over: it
# works for 7 days (cell.FirstLinkValid).
link_over() { perl -MPOSIX -e 'exit !($ARGV[0] lt strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - 7 * 86400)))' "$1"; }

private_ip() { [[ $1 =~ ^(10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.)[0-9.]+$ ]]; }

# dns_ports prints the ports of a naming-service DNS server (E-443) as flow
# YAML: port 53, UDP and TCP, on the IPv4 address $1 and the IPv6 address $2
# (may be empty) of its machine, to Knot's 5353 inside (5354 for IPv6).
dns_ports() {
  local ip suffix out=""
  for ip in "$1" "${2:-}"; do
    [ -n "$ip" ] || continue
    [[ $ip =~ ^[0-9a-fA-F.:]+$ ]] || { echo "not an address: $ip" >&2; return 1; }
    suffix="" port=5353
    [[ $ip != *:* ]] || suffix=6 port=5354
    out+="${out:+, }{name: dns-udp$suffix, containerPort: $port, protocol: UDP, hostPort: 53, hostIP: \"$ip\"}"
    out+=", {name: dns-tcp$suffix, containerPort: $port, protocol: TCP, hostPort: 53, hostIP: \"$ip\"}"
  done
  echo "$out"
}

# public_ip6 prints the stable address from the internet's IPv6 space
# (2000::/3) of the interface with the IPv6 default route (ip -o -6 addr
# show scope global output on stdin, that route on fd 3), nothing without
# one: the cell's IPv6 address (E-435). A temporary one changes daily.
public_ip6() {
  local dev
  dev=$(awk '{for (i = 1; i < NF; i++) if ($i == "dev") {print $(i + 1); exit}}' <&3)
  [ -n "$dev" ] || return 0
  awk -v dev="$dev" '$2 == dev && $0 !~ / (temporary|deprecated|tentative|dadfailed)( |$)/ {split($4, a, "/"); if (a[1] ~ /^[23]/) {print a[1]; exit}}'
}

# route_ip4 prints the machine's IPv4 address, the source of its default
# route; nothing without one.
route_ip4() { ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}' || true; }

# own_ip6 prints the machine's address for public_ip6, on a cell that runs
# IPv6 (E-432, E-435): k3s's config says so after the first run.
own_ip6() {
  local config=/etc/rancher/k3s/config.yaml
  if { [ -f "$config" ] && awk '$1 == "node-ip:" && $2 ~ /,/ {f = 1} END {exit !f}' "$config"; } ||
    { [ ! -f "$config" ] && [ "${CELL_IPV6:-1}" = 1 ]; }; then
    ip -o -6 addr show scope global | public_ip6 3< <(ip -6 route show default)
  fi
}

# seen_ip4 <naming service> prints the public IPv4 address it sees this
# machine at: the router's in front of it. Nothing when it does not answer.
seen_ip4() {
  local seen
  seen=$(curl -4 -fsS --max-time 10 "$1/v0/address" 2>/dev/null | sed -n 's/.*"address":"\([0-9.]*\)".*/\1/p') || true
  [ -z "$seen" ] || private_ip "$seen" || echo "$seen"
}

# held_addrs prints the addresses a machine holds for good (ip -o addr on
# stdin), one per line: no temporary one and none its network took back.
held_addrs() { awk '$0 !~ / (temporary|deprecated|tentative|dadfailed)( |$)/ {split($4, a, "/"); print a[1]}'; }

# moved_addresses prints the settings with which install.sh takes the cell's
# new addresses (E-453), nothing while those of its last run hold: $1 the
# file that run left in /etc/cell/addresses, $2 and $3 the machine's IPv4
# and IPv6 address now, $4 the one the internet sees it at, stdin held_addrs.
# An address follows only if the last run used the one it found itself, so
# one a person chose stays, and the machine's own only once it lost it:
# another default route is no move.
moved_addresses() {
  local node="" ip4="" ip6="" public="" found4="" found6="" foundpublic="" key value held
  while IFS='=' read -r key value; do
    case $key in node | ip4 | ip6 | public | found4 | found6 | foundpublic) printf -v "$key" %s "$value" ;; esac
  done <"$1"
  held=" $(xargs) "
  if [ -n "$2" ] && [ -n "$ip4" ] && [ "$ip4" = "$found4" ] && [ "$2" != "$ip4" ] && [[ $held != *" $ip4 "* ]]; then
    echo "CELL_INGRESS_IP=$2"
    [ "$node" != "$ip4" ] || echo "CELL_NODE_IP=$2"
  fi
  if [ "$ip6" = "$found6" ] && [ "$3" != "$ip6" ] && { [ -z "$ip6" ] || [[ $held != *" $ip6 "* ]]; }; then
    echo "CELL_INGRESS_IP6=${3:-none}"
  fi
  if [ -n "$4" ] && [ -n "$public" ] && [ "$public" = "$foundpublic" ] && [ "$4" != "$public" ]; then echo "CELL_PUBLIC_IP=$4"; fi
}

# mail_address prints the address of the cell's own mail server, from the
# ingress address $1 and the source $2 its mail leaves with (E-122): the
# ingress address, when mail leaves from it or from a private address behind
# it (1:1 NAT). Else nothing: the mail certificate is checked over the ingress
# (E-53), and receivers check the address mail leaves with (SPF, PTR).
mail_address() {
  private_ip "$1" || [ "$1" = 127.0.0.1 ] && return 0
  [ -z "$2" ] || private_ip "$2" || [ "$2" = "$1" ] || return 0
  echo "$1"
}

# no_mail_server stops the run while a mail server an earlier run started is
# there, on a cell that has no own one now (E-122): moving or removing it, and
# the mail it holds, is the admin's.
no_mail_server() {
  local out
  if out=$(kubectl -n cell-system get deployment/mail -o name 2>&1); then
    refuse "an earlier run started the cell's own mail server, which now runs only where the cell's mail leaves from its address $CELL_INGRESS_IP (E-122). Make the server send from that address, or use another mail server (console, System mail) and remove the own one: kubectl -n cell-system delete deployment/mail configmap/cell-mail-dns (its mail stays in its volumes). Then run the installer again."
  fi
  [[ $out == *NotFound* ]] || die "read deployment cell-system/mail: $out"
}

# private_addrs prints the private IPv4 addresses (ip -o -4 addr on stdin) of
# network cards: interfaces with a device under the sysfs net dir $1, not
# bridges or tunnels like docker0 or flannel.
private_addrs() {
  local dev cidr
  while read -r _ dev _ cidr _; do
    private_ip "${cidr%/*}" && [ -e "$1/$dev/device" ] && echo "${cidr%/*}"
  done
  return 0
}

# old_images prints the IDs of a repository's images other than the one of
# tag (crictl images --no-trunc on stdin); nothing while tag is missing.
# The names compare as strings: tag 01 is not tag 1.
old_images() {
  awk -v repo="$1" -v tag="$2" '($1 "") == (repo "") {id[$3]; if (($2 "") == (tag "")) keep = $3}
    END {if (keep != "") for (i in id) if (i != keep) print i}'
}

# configured tells from the output of kubectl apply whether a resource that
# existed was changed (programs that read their configuration once need a
# restart then).
configured() { grep -qx "$2 configured" <<<"$1"; }

# secret_value prints one key of a secret. A missing secret prints nothing;
# any other error (API unreachable, forbidden) aborts.
secret_value() {
  local out
  if ! out=$(kubectl -n "$1" get secret "$2" -o "jsonpath={.data.${3//./\\.}}" 2>&1); then
    [[ $out == *NotFound* ]] && return 0
    die "read secret $1/$2: $out"
  fi
  printf '%s' "$out" | base64 -d
}

# stored_backup_target keeps the backup target of an earlier run when the
# environment names none: it sets stored to the stored rclone.conf. A failed
# read aborts, so that a rerun never mistakes an unreachable API for a cell
# without a target.
stored_backup_target() {
  stored=""
  [ -z "${CELL_BACKUP_S3_ENDPOINT:-}" ] || return 0
  stored=$(secret_value cell-system backup-target rclone.conf)
}

# backup_endpoint_ok tells whether $1 may be an S3 backup target's endpoint
# (E-68): https, or plain http only with $2 = true and an IP address of a
# private network as its host, never a host name. The API and the operator
# have the same rule (cell.CheckBackupEndpoint); both test
# internal/cell/testdata/endpoints.txt.
backup_endpoint_ok() {
  python3 - "$1" "$2" <<'PY'
import ipaddress, sys, urllib.parse
endpoint, private = sys.argv[1], sys.argv[2] == "true"
# urlsplit drops line breaks and tabs; the endpoint goes into rclone.conf.
if any(c <= " " or c >= "\x7f" for c in endpoint):
    sys.exit(1)
try:
    u = urllib.parse.urlsplit(endpoint)
    host = u.hostname or ""
except ValueError:
    sys.exit(1)
if u.scheme == "https":
    sys.exit(0)
if u.scheme != "http" or not private or "%" in host:
    sys.exit(1)
try:
    ip = ipaddress.ip_address(host)
except ValueError:
    sys.exit(1)
if ip.version == 6 and ip.ipv4_mapped:
    ip = ip.ipv4_mapped
nets = ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "169.254.0.0/16", "100.64.0.0/10", "::1/128", "fe80::/10", "fc00::/7"]
sys.exit(0 if any(ip in ipaddress.ip_network(n) for n in nets) else 1)
PY
}

# s3_env_ok stops the installer before it changes anything when the
# CELL_BACKUP_S3_* variables name an endpoint it refuses (E-68) or hold
# what rclone's config parser reads as more than the value, as
# cell.TargetRequest.Check refuses it.
s3_env_ok() {
  local v bad="[\"'\`%\\#;]"
  for v in CELL_BACKUP_S3_ENDPOINT CELL_BACKUP_S3_ACCESS_KEY CELL_BACKUP_S3_SECRET_KEY CELL_BACKUP_S3_REGION; do
    [[ ${!v:-x} =~ ^[[:graph:]]+$ && ! ${!v:-x} =~ $bad ]] || refuse "$v holds spaces, control characters or any of $bad"
  done
  backup_endpoint_ok "$CELL_BACKUP_S3_ENDPOINT" "${CELL_BACKUP_S3_PRIVATE_NETWORK:-false}" ||
    refuse "CELL_BACKUP_S3_ENDPOINT must be https; plain http only with CELL_BACKUP_S3_PRIVATE_NETWORK=true and an IP address of a private network (10/8, 172.16/12, 192.168/16, loopback, link-local, 100.64/10, fc00::/7) as its host"
}

# own_backup_folder prints the folder of the cell with the backup key $2: its
# domain $1 and a mark of the key (E-1784). A new cell never writes among the
# backups of the one before under the same domain, which another key locks, and
# a lost cell's key leads back to its own. As cell.BackupFolder makes it; both
# test internal/cell/testdata/folders.txt.
own_backup_folder() {
  KEY=$2 python3 -c 'import hashlib, os, sys
print(sys.argv[1] + "-" + hashlib.scrypt(os.environb[b"KEY"], salt=b"cell-backup-folder", n=16384, r=8, p=1, dklen=3).hex())' "$1"
}

# backup_password_kept stops a run whose CELL_BACKUP_PASSWORD differs from
# the cell's backup key: the key encrypts every backup and never changes.
backup_password_kept() {
  local kept
  kept=$(secret_value cell-system backup-target password)
  [ -z "${CELL_BACKUP_PASSWORD:-}" ] || [ -z "$kept" ] || [ "$CELL_BACKUP_PASSWORD" = "$kept" ] ||
    refuse "CELL_BACKUP_PASSWORD differs from the cell's backup key; the key encrypts the backups and never changes"
}

# keep_live_backup_target runs after bootstrap chose conf, root and prefix
# from the environment. On a cell with a gateway only
# the operator writes the target (E-69): backup_kept=1 tells bootstrap to
# leave Secret backup-target as it is, so a switch meanwhile is never
# undone. A target named again goes through the operator's checked switch,
# as one set in the console: backup_request=1 asks request_backup_target to
# hand the S3 target over once the new operator runs. The same target again
# changes nothing. A failed read aborts, as in stored_backup_target.
keep_live_backup_target() {
  backup_request="" backup_kept=""
  local key was_conf was_root was_prefix
  key=$(secret_value cell-system backup-target gatewayKey) || return
  [ -n "$key" ] || return 0
  backup_kept=1
  [ -z "$stored" ] && [ -n "$conf" ] || return 0
  was_conf=$(secret_value cell-system backup-target rclone.conf) || return
  was_root=$(secret_value cell-system backup-target root) || return
  was_prefix=$(secret_value cell-system backup-target prefix) || return
  # Without a prefix named, the cell's own (the console may have set one).
  if [ -z "${CELL_BACKUP_PREFIX:-}${CELL_BACKUP_S3_PREFIX:-}" ] && [ -n "$was_prefix" ]; then
    root=${root%"$prefix"}$was_prefix prefix=$was_prefix
  # Named, but in use by others: the cell's own is beside it (E-1784).
  elif [ "$was_prefix" = "$(own_backup_folder "$prefix" "$(secret_value cell-system backup-target password)")" ]; then
    root=${root%"$prefix"}$was_prefix prefix=$was_prefix
  fi
  [ "$conf" != "$was_conf" ] || [ "$root" != "$was_root" ] || return 0
  backup_request=1
  where="the stored target; the operator checks $where and switches to it after the Operator step"
  conf=$was_conf root=$was_root prefix=$was_prefix
}

# error_kind prints only the kind of the kubectl error in $1, such as
# "Error from server (AlreadyExists)"; the rest can quote secret values.
error_kind() {
  head -n 1 <<<"$1" | grep -oE '^(error|Error from server( \([A-Za-z]+\))?)' || echo "no error kind"
}

# request_backup_target asks the operator to check the CELL_BACKUP_S3_*
# target and switch to it under the gateway lock, the path the API takes
# (E-60, E-69), and waits for the result. Values go through stdin, never
# the command line.
request_backup_target() {
  local at out kind uid private=false deadline=$((SECONDS + 1200))
  [ "${CELL_BACKUP_S3_PRIVATE_NETWORK:-}" != true ] || private=true
  at=$(python3 -c 'import datetime; print(datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z"))')
  if ! out=$(data_manifest cell-system backup-target-request endpoint="$CELL_BACKUP_S3_ENDPOINT" region="${CELL_BACKUP_S3_REGION:-}" \
    bucket="$CELL_BACKUP_S3_BUCKET" prefix="${CELL_BACKUP_PREFIX:-${CELL_BACKUP_S3_PREFIX:-}}" \
    accessKey="$CELL_BACKUP_S3_ACCESS_KEY" secretKey="$CELL_BACKUP_S3_SECRET_KEY" privateNetwork="$private" \
    requester=installer requestedAt="$at" | kubectl create -f - -o 'jsonpath={.metadata.uid}' 2>&1); then
    kind=$(error_kind "$out")
    [ "$kind" != "Error from server (AlreadyExists)" ] ||
      die "a backup target is being checked already; wait for its result in the console under Backups, then run again"
    die "asking the operator for the backup target failed ($kind); the rest of the message is withheld, it can hold the keys"
  fi
  uid=$out
  [ -n "$uid" ] || die "the backup target request has no UID"
  progress "the operator checks the target and switches to it"
  # ponytail: a fixed 20 min; the switch waits for running backups first.
  while :; do
    out=$(kubectl -n cell-system get secret backup-target-request --ignore-not-found -o name) ||
      die "could not read the backup target request"
    [ -n "$out" ] || break
    [ "$SECONDS" -lt "$deadline" ] || die "the backup target is still being checked after 20 min; the console shows the check under Backups"
    sleep 5
  done
  # The result of this request, told by its UID: a later one may have ended too.
  out=$(kubectl -n cell-system get configmap backup-target-status -o json | UID_ASKED=$uid python3 -c 'import json, os, sys
d = json.load(sys.stdin).get("data") or {}
c = json.loads(d.get("target.json") or "{}").get("check") or {}
print("another check answered last" if d.get("request") != os.environ["UID_ASKED"] else
      "passed" if c.get("state") == "passed" else "not passed: " + (c.get("message") or "no result"))') ||
    die "could not read the result of the backup target check"
  [ "$out" = passed ] || die "the operator did not switch to the backup target: $out"
  note "target: $CELL_BACKUP_S3_ENDPOINT/$CELL_BACKUP_S3_BUCKET, checked and switched to by the operator"
}

# apply_secret applies the Secret manifest on stdin and prints what kubectl
# says. A failed apply can quote the manifest, values and all: of its
# message only kubectl's kind of error reaches the log.
apply_secret() {
  local out rc=0
  out=$(kubectl apply -f - 2>&1) || rc=$?
  if [ "$rc" -eq 0 ]; then
    printf '%s\n' "$out"
    return 0
  fi
  printf 'applying a Secret failed (exit %s, %s); the rest of the message is withheld, it can hold the values\n' "$rc" \
    "$(error_kind "$out")" >&2
  return "$rc"
}

# data_manifest prints a Secret in namespace $1 named $2 with KEY=VALUE
# pairs from the other arguments; values may span lines and keys may hold
# dots. Values travel through pipes, never through the argv of another
# process.
data_manifest() {
  local kv
  printf 'apiVersion: v1\nkind: Secret\nmetadata:\n  name: %s\n  namespace: %s\ntype: Opaque\ndata:\n' "$2" "$1"
  shift 2
  for kv in "$@"; do
    # Quoted: an empty value is "", not null.
    printf '  %s: "%s"\n' "${kv%%=*}" "$(printf '%s' "${kv#*=}" | base64 | tr -d '\n')"
  done
}

# backup_target_manifest prints the backup-target Secret: rclone.conf from
# the first argument (empty: no target yet), KEY=VALUE pairs from the others.
# Without a final line break, as the operator writes it (cell.S3RcloneConf):
# a target set in the console stays unchanged when the installer runs again.
backup_target_manifest() {
  local conf=$1
  shift
  data_manifest cell-system backup-target "rclone.conf=$conf" "$@"
}

# names_accounts prints the acme-dns accounts of a cell with an address from
# the naming service (E-55): the accounts in $1 (JSON, may be empty) plus one
# for each platform host named in the other arguments ("": the cell domain
# itself, for the wildcard of E-422). cert-manager looks an
# account up by host; the operator adds the apps' hosts the same way.
# Credentials come from the environment, not from argv.
names_accounts() {
  EXISTING=$1 python3 - "${@:2}" <<'PY'
import json, os, sys
accounts = json.loads(os.environ.get("EXISTING") or "{}")
for sub in sys.argv[1:]:
    host = sub + "." + os.environ["CELL_DOMAIN"] if sub else os.environ["CELL_DOMAIN"]
    accounts.setdefault(host, {"username": os.environ["CELL_NAMES_LABEL"], "password": os.environ["CELL_NAMES_TOKEN"],
                               "fulldomain": host, "subdomain": sub, "allowfrom": []})
print(json.dumps(accounts, sort_keys=True, separators=(",", ":")))
PY
}

# names_accounts_manifest prints the cell-acme-dns Secret with the stored
# accounts plus the platform hosts named in the arguments. A failed read
# aborts: writing without the stored accounts would drop the apps' hosts.
names_accounts_manifest() {
  local existing accounts
  existing=$(secret_value cert-manager cell-acme-dns accounts.json) || return
  accounts=$(names_accounts "$existing" "$@") || return
  data_manifest cert-manager cell-acme-dns accounts.json="$accounts"
}

# secret_manifest prints a Secret with KEY=VALUE pairs from the arguments.
# Values travel through a pipe, never through the argv of another process.
secret_manifest() {
  local ns=$1 name=$2 type=$3
  shift 3
  kubectl -n "$ns" create secret generic "$name" --type="$type" \
    --from-env-file=<(printf '%s\n' "$@") --dry-run=client -o yaml
}

# ensure_secret creates a secret once and never touches it again.
# Creating fails loudly if it appeared in the meantime.
ensure_secret() {
  local ns=$1 name=$2 out
  if out=$(kubectl -n "$ns" get secret "$name" -o name 2>&1); then
    return 0
  fi
  [[ $out == *NotFound* ]] || die "read secret $ns/$name: $out"
  secret_manifest "$@" | kubectl create -f - >/dev/null
}

# build_image builds an image unless it exists, imports it into the k3d cell
# unless it is there, and prints its reference. The tag is a hash of the
# sources, so unchanged code is a no-op. Every failure is returned: callers
# use $(...), where errexit does not apply.
# Usage: build_image <name> <docker target> <repo root> <cell> <sources...>
build_image() {
  local name=$1 target=$2 root=$3 cell=$4 hash ref
  shift 4
  hash=$(cd "$root" && find "$@" -type f ! -name '*_test.go' ! -path '*/testdata/*' \
    ! -path '*/node_modules/*' ! -path 'console/dist/*' ! -path 'console/test-results/*' ! -path 'console/playwright-report/*' \
    ! -path 'console/src/lib/api/schema.d.ts' | sort | xargs shasum | shasum | cut -c1-12) || return 1
  [ -n "$hash" ] || return 1
  ref=$name:$hash
  if ! docker image inspect "$ref" >/dev/null 2>&1; then
    docker build -q --target "$target" -t "$ref" "$root" >/dev/null || return 1
  fi
  if ! docker exec "k3d-$cell-server-0" ctr -n k8s.io images ls -q | grep -q "$ref\$"; then
    k3d image import "$ref" -c "$cell" >/dev/null || return 1
  fi
  echo "$ref"
}

# hold_lock <file> holds the lock on <file> in fd 8 or fails at once. From
# get.sh, fd 8 is that file and locked already (flock on it succeeds again);
# an fd 8 open on anything else is replaced.
hold_lock() {
  if fd8_is "$1" && flock -n 8; then return 0; fi
  exec 8>"$1" && flock -n 8
}

# fd8_is <file>: fd 8 is open on <file> (same device and inode).
fd8_is() {
  perl -e 'open(my $f, "<&=", 8) or exit 1; my @a = stat($f); my @b = stat($ARGV[0]) or exit 1; exit !($a[0] == $b[0] && $a[1] == $b[1])' "$1" 2>/dev/null
}
