# One commit of a repository.
git init -q "$WORK/src"
cd "$WORK/src"
git remote add copy "$URL"
as copy git fetch -q --depth 1 --no-tags copy "${REF:-HEAD}"
git checkout -q --detach FETCH_HEAD
