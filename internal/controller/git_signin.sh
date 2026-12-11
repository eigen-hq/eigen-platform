# Signs in at a Git repository (E-499): a token over https or a key over
# ssh, from this container's environment. Nothing of it goes to /work, which
# the job's other containers share. Runs before clone.sh or adapt.sh.
set -eu
umask 022
export LC_ALL=C
S="${SIGNIN:-/tmp}"

# as <copy|project> <command...> runs a command signed in at that repository.
as() {
	if [ "$1" = project ]; then
		url=$PROJECT user=${PROJECT_USER:-} token=${PROJECT_TOKEN:-} key=${PROJECT_KEY:-} hosts=${PROJECT_HOSTS:-}
	else
		url=$URL user=${GIT_USER:-} token=${GIT_TOKEN:-} key=${GIT_KEY:-} hosts=${GIT_HOSTS:-}
	fi
	who=$1
	shift
	if [ -n "$key" ]; then
		(umask 077 && printf '%s\n' "$key" >"$S/$who.key" && printf '%s\n' "$hosts" >"$S/$who.hosts")
		GIT_SSH_COMMAND="ssh -F none -i $S/$who.key -o IdentitiesOnly=yes -o BatchMode=yes -o UserKnownHostsFile=$S/$who.hosts -o StrictHostKeyChecking=yes -o ConnectTimeout=20" "$@"
	elif [ -n "$token" ]; then
		# For this repository's host alone: a redirect elsewhere gets nothing.
		site=$(printf '%s' "$url" | sed -E 's#^(https://[^/]+).*#\1#')
		SIGNIN_USER=${user:-git} SIGNIN_TOKEN=$token GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0="credential.$site.helper" \
			GIT_CONFIG_VALUE_0='!f() { test "$1" = get || exit 0; echo "username=$SIGNIN_USER"; echo "password=$SIGNIN_TOKEN"; }; f' "$@"
	else
		"$@"
	fi
}
