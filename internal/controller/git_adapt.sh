# Puts the changes of a copied repository (URL at REF) onto a version of the
# project it comes from (PROJECT at TAKE), or finds out which version the
# copy is on when there is no TAKE (E-497). Git alone decides: the source
# ends up in $WORK/src, at the copy's commit, with the merged files when they
# fit; what it found goes to $WORK/fit, which /source pack reads. The same
# commits give the same files every time.
out=$WORK/fit
mkdir -p "$out"
git init -q "$WORK/src"
cd "$WORK/src"
git config gc.auto 0
git config maintenance.auto false
git config core.quotePath false
export GIT_AUTHOR_NAME=cell GIT_AUTHOR_EMAIL=cell@localhost GIT_AUTHOR_DATE='@0 +0000'
export GIT_COMMITTER_NAME=cell GIT_COMMITTER_EMAIL=cell@localhost GIT_COMMITTER_DATE='@0 +0000'

commit() { git rev-parse -q --verify "refs/tags/$1^{commit}" || git rev-parse -q --verify "$1^{commit}"; }
# files brings the files of a commit of the project here.
files() { as project git checkout -q -f --detach "$1"; }
# The same tags internal/api follows (release): versions, no pre-releases.
releases() { git tag --sort=-v:refname "$@" | grep -E '^v?[0-9]+(\.[0-9]+){0,2}(\+[0-9A-Za-z.-]+)?$' || true; }
# put <base> <changes> <version>: what <changes> changed since <base>, on
# <version>; the files in $tree, and 1 when some collide.
put() {
	rc=0
	git merge-tree --write-tree --name-only --merge-base="$1" "$2" "$3" >"$out/merge" || rc=$?
	[ "$rc" -le 1 ] || exit "$rc"
	tree=$(head -n 1 "$out/merge")
	return "$rc"
}

# The whole history, files only for the commits it needs. The copy's files
# come first, while it is the only repository known: the project does not
# have them.
git remote add copy "$URL"
as copy git fetch -q --no-tags --filter=blob:none copy "+${REF:-HEAD}:refs/cell/copy"
copy=$(git rev-parse "refs/cell/copy^{commit}")
as copy git checkout -q --detach "$copy"
# Its files are here; the rest are the project's, and nobody else is asked.
git remote remove copy
git remote add project "$PROJECT"
git config extensions.partialClone project
as project git fetch -q --filter=blob:none project '+refs/tags/*:refs/tags/*' '+HEAD:refs/cell/project'
if [ -n "${BRANCH:-}" ]; then
	as project git fetch -q --no-tags --filter=blob:none project "+refs/heads/$BRANCH:refs/cell/project"
fi

take=
if [ -n "${TAKE:-}" ]; then
	take=$(commit "$TAKE") || { echo "the project has no version $TAKE any more" >&2; exit 1; }
fi
on=$(releases --merged "$copy" | head -n 1)

# What the changes are counted from: the newest commit both have, or the
# release the copy is on when that one is tagged beside the project's main
# line, where the two share only an older commit.
base=$(git merge-base "$copy" "${take:-refs/cell/project}" || true)
from=
if [ -n "$on" ]; then
	release=$(commit "$on")
	if [ -z "$base" ] || ! git merge-base --is-ancestor "$release" "$base"; then
		base=$release
	fi
	[ "$release" != "$base" ] || from=$on
elif [ -z "$base" ] && [ -n "${BASE:-}" ]; then
	base=$(commit "$BASE") || { echo "the project has no version $BASE" >&2; exit 1; }
	from=$BASE
fi

tree=$(git rev-parse "$copy^{tree}")
steps=0
result=Fits
before=$base
version=${TAKE:-${on:-$from}}
if [ -z "$take" ]; then
	:
elif git merge-base --is-ancestor "$take" "$copy"; then
	base=$take from=$TAKE version=${on:-$TAKE} # the copy has it already, or a newer one
elif [ -z "$base" ]; then
	result=Unrelated
else
	for v in ${THROUGH:-}; do
		c=$(commit "$v") || continue
		git merge-base --is-ancestor "$c" "$copy" || before=$c
	done
	files "$base"
	files "$before"
	files "$take"
	if ! put "$base" "$copy" "$take"; then
		# Version by version, as they came: each is closer to the last than
		# the newest is to where the copy started.
		mv "$out/merge" "$out/collisions"
		collided=$tree at=$copy last=$base
		for v in ${THROUGH:-}; do
			c=$(commit "$v") || continue
			! git merge-base --is-ancestor "$c" "$copy" || continue
			files "$c"
			if ! put "$last" "$at" "$c"; then
				steps=0
				break
			fi
			at=$(git commit-tree "$tree" -p "$at" -p "$c" -m "cell: $v")
			last=$c steps=$((steps + 1))
		done
		if [ "$steps" = 0 ] || ! put "$last" "$at" "$take"; then
			result=Collides steps=0 tree=$collided
		fi
	fi
fi

cat >"$out/state" <<END
result $result
copy $copy
project $take
version $version
base $base
baseVersion $from
tree $tree
steps $steps
END
git log -n 20 --no-merges --format='%h%x09%s' "$copy" --not --tags refs/cell/project >"$out/commits"
git rev-list --count --no-merges "$copy" --not --tags refs/cell/project >"$out/commitCount"
[ -z "$base" ] || git diff-tree -r --no-renames --name-only "$base" "$copy" >"$out/files"

if [ "$result" = Collides ]; then
	sed '1d;/^$/,$d' "$out/collisions" >"$out/paths"
	n=0
	while IFS= read -r p && [ "$n" -lt 20 ]; do
		n=$((n + 1))
		GIT_LITERAL_PATHSPECS=1 git log -n 5 --no-merges --format="$n%x09ours%x09%h%x09%s" "$copy" --not --tags refs/cell/project -- "$p" </dev/null
		GIT_LITERAL_PATHSPECS=1 git log -n 5 --no-merges --format="$n%x09theirs%x09%h%x09%s" "$base..$take" -- "$p" </dev/null
		git cat-file blob "$tree:$p" 2>/dev/null </dev/null | head -c 2000000 >"$out/file$n" || true
	done <"$out/paths" >"$out/history"
fi

if [ -n "$take" ] && [ -n "$before" ] && [ "$before" != "$take" ]; then
	holes() { grep -oiE 'CVE-[0-9]{4}-[0-9]{4,7}|GHSA(-[0-9a-z]{4}){3}' | sort -u || true; }
	# Named by what is new in it, and not by what runs already.
	git log --format=%B "$take..$before" | holes >"$out/known"
	{
		git log --format=%B "$before..$take"
		git diff "$before" "$take" -- ':(top,icase)change*' ':(top,icase)history*' ':(top,icase)news*' ':(top,icase)release*' ':(top,icase)security*' | grep '^+' || true
	} | holes >"$out/named"
	# busybox's grep takes an empty list of patterns for one that fits all.
	if [ -s "$out/known" ]; then
		grep -vixFf "$out/known" "$out/named" >"$out/security" || true
	else
		mv "$out/named" "$out/security"
	fi
fi

git checkout -q -f --detach "$copy"
[ "$result" != Fits ] || git read-tree --reset -u "$tree"
