# Gives {{NAME}} read access to this company's Google Workspace for the move.
# Paste it into Google Cloud Shell as a super admin. It makes a project of its
# own with one account that can only read, and hands its key to {{NAME}}.
(
say() { printf '\n\033[1m%s\033[0m\n' "$1"; }
try() { for i in $(seq "$1"); do "${@:2}" >/tmp/move.log 2>&1 && return 0; grep -q TOS_NOT_ACCEPTED /tmp/move.log && return 1; sleep 10; done; return 1; }
stop() { say "$1"; tail -5 /tmp/move.log; exit 1; }
me=$(gcloud auth list --filter=status:ACTIVE --format='value(account)')
project="move-$(date +%s)"
account="move@$project.iam.gserviceaccount.com"
say "1 of 4  A project of its own ..."
try 3 gcloud projects create "$project" --name="Move" --quiet || stop "Google made no project. Open https://console.cloud.google.com once, accept the terms there and paste this again."
say "2 of 4  Reading mail, calendars, contacts and files (about a minute) ..."
try 6 gcloud services enable admin.googleapis.com gmail.googleapis.com calendar-json.googleapis.com people.googleapis.com drive.googleapis.com iam.googleapis.com orgpolicy.googleapis.com --project="$project" --quiet ||
  stop "Google wants its terms accepted first: https://console.developers.google.com/terms/universal and https://console.developers.google.com/terms/appsadmin . Then paste this again."
say "3 of 4  The account that reads ..."
try 6 gcloud iam service-accounts create move --display-name="Move" --project="$project" --quiet || stop "Google made no account."
rm -f move-key.json
key() { gcloud iam service-accounts keys create move-key.json --iam-account="$account" --project="$project" --quiet; }
if ! try 1 key; then
  say "        Your company allows no keys. Allowing one, for this project alone (up to five minutes) ..."
  org=$(gcloud projects get-ancestors "$project" --format='csv[no-heading](id,type)' | sed -n 's/,organization$//p')
  role() { gcloud organizations "$1-iam-policy-binding" "$org" --member="user:$me" --role=roles/orgpolicy.policyAdmin --condition=None --quiet >/dev/null 2>&1; }
  had=$(gcloud organizations get-iam-policy "$org" --flatten='bindings[].members' --filter="bindings.role=roles/orgpolicy.policyAdmin AND bindings.members=user:$me" --format='value(bindings.role)' 2>/dev/null)
  [ -n "$had" ] || role add
  allow() { printf 'name: projects/%s/policies/%s\nspec:\n  rules:\n    - enforce: false\n' "$project" "$1" | gcloud org-policies set-policy /dev/stdin --quiet; }
  for p in iam.disableServiceAccountKeyCreation iam.managed.disableServiceAccountKeyCreation; do try 6 allow "$p"; done
  [ -n "$had" ] || role remove
  try 30 key || stop "Google still allows no key here. Try again in an hour, or ask whoever looks after your Google Cloud."
fi
# So that {{NAME}} can delete the key itself when the move is done.
try 3 gcloud iam service-accounts add-iam-policy-binding "$account" --member="serviceAccount:$account" --role=roles/iam.serviceAccountKeyAdmin --project="$project" --quiet
say "4 of 4  Handing it to {{NAME}} ..."
python3 -c 'import json,sys; print(json.dumps({"admin": sys.argv[1], "key": open("move-key.json").read()}))' "$me" > move-hand.json
if curl -fsS -m 20 -X PUT -H 'Content-Type: application/json' -H 'Authorization: Bearer {{CODE}}' --data-binary @move-hand.json '{{URL}}' >/tmp/move.log 2>&1; then
  say "Done. Go back to {{NAME}}: it goes on there. You can close this window."
  rm -f move-key.json
else
  say "Google cannot reach {{NAME}} from here. The key downloads now: give the file to {{NAME}} on the page you came from."
  cloudshell download move-key.json
fi
rm -f move-hand.json
)
