#!/usr/bin/env bash
# Seeds the local dev stack through the gateway, so seeded data goes through
# the same rules as real data. Safe to rerun: existing accounts, organizations
# and roles are reused, and members are reset to their seeded roles.
#   SEED_BASE_URL  gateway to seed (default http://localhost:10310)
set -euo pipefail

base_url=${SEED_BASE_URL:-http://localhost:10310}
password=password

# api METHOD PATH [JSON] [TOKEN] sets $status and $response.
api() {
  local method=$1 path=$2 body=${3:-} token=${4:-}
  local args=(-sS -X "$method" -w $'\n%{http_code}' "$base_url$path")
  [[ -n $body ]] && args+=(-H 'Content-Type: application/json' -d "$body")
  [[ -n $token ]] && args+=(-H "Authorization: Bearer $token")
  local out
  if ! out=$(curl "${args[@]}" 2>/dev/null); then
    status=000
    response="could not connect to $base_url"
    return
  fi
  status=${out##*$'\n'}
  response=${out%$'\n'*}
}

# query EXPR [ARG...] evaluates a Python expression against the last response's
# data (d, with the gateway envelope unwrapped) and arguments (a).
query() {
  python3 -c 'import json, sys
body = json.loads(sys.argv[1])
d, a = body.get("data", body), sys.argv[3:]
print(eval(sys.argv[2]))' "$response" "$@"
}

fail() {
  echo "seed: $1 (status $status): $response" >&2
  exit 1
}

expect() {
  [[ $status == "$1" ]] || fail "$2"
}

# token_claim TOKEN NAME prints one claim from an access token's payload.
token_claim() {
  python3 -c 'import base64, json, sys
payload = sys.argv[1].split(".")[1]
print(json.loads(base64.urlsafe_b64decode(payload + "=" * (-len(payload) % 4))).get(sys.argv[2]))' "$1" "$2"
}

# enable_flag KEY TARGET turns a feature flag on for an email or an
# organization through admin's form.
enable_flag() {
  local out
  out=$(curl -sS -o /dev/null -w '%{http_code}' -X POST --data-urlencode "target=$2" \
    "$base_url/admin/flags/$1/targets" 2>/dev/null) || out=000
  status=$out response=""
  expect 303 "turn on $1 for $2"
  echo "turned on $1 for $2"
}

# verify_email EMAIL marks a seeded account verified in the local Postgres,
# since verification codes only go out by email.
verify_email() {
  docker compose exec -T postgres psql -U mapache -d mapache -qc \
    "UPDATE auth.entities SET email_verified_at = now() WHERE email = '$1' AND email_verified_at IS NULL" >/dev/null ||
    { status=000 response="could not reach the compose postgres"; fail "verify $1"; }
  echo "verified $1"
}

# ensure_user EMAIL [FIRST LAST] registers the account if needed, saves its
# profile when names are given, and leaves its token and entity ID in $token
# and $entity_id.
ensure_user() {
  local email=$1 first=${2:-} last=${3:-}
  local credentials
  credentials=$(printf '{"email":"%s","password":"%s"}' "$email" "$password")

  api POST /api/auth/register "$credentials"
  case $status in
    201) echo "created $email" ;;
    409) echo "found $email" ;;
    *) fail "register $email" ;;
  esac

  api POST /api/auth/login "$credentials"
  expect 200 "log in as $email (did its password change?)"
  token=$(query 'd["access_token"]')
  if [[ $(token_claim "$token" email_verified) != True ]]; then
    verify_email "$email"
    api POST /api/auth/login "$credentials"
    expect 200 "log in as $email after verifying"
    token=$(query 'd["access_token"]')
  fi

  if [[ -n $first ]]; then
    api PUT /api/core/users/@me "$(printf '{"first_name":"%s","last_name":"%s"}' "$first" "$last")" "$token"
    expect 200 "save profile for $email"
  else
    api GET /api/core/users/@me "" "$token"
    expect 200 "read $email"
  fi
  entity_id=$(query 'd["entity_id"]')
}

# ensure_org NAME SLUG creates the organization as the admin unless they
# already belong to one with that slug, and leaves its ID in $org_id.
ensure_org() {
  local name=$1 slug=$2
  api GET /api/core/orgs "" "$admin_token"
  expect 200 "list organizations"
  org_id=$(query 'next((o["id"] for o in d if o["slug"] == a[0]), "")' "$slug")
  if [[ -n $org_id ]]; then
    echo "found $name"
    return
  fi
  api POST /api/core/orgs "$(printf '{"name":"%s","slug":"%s"}' "$name" "$slug")" "$admin_token"
  expect 201 "create $name"
  org_id=$(query 'd["id"]')
  echo "created $name"
}

# role_id ORG NAME prints the ID of the organization's role with that name.
role_id() {
  api GET "/api/core/orgs/$1/roles" "" "$admin_token"
  expect 200 "list roles"
  query 'next((r["id"] for r in d if r["name"] == a[0]), "")' "$2"
}

# ensure_role ORG NAME DESCRIPTION PERMISSIONS_JSON creates a custom role if
# it is missing and sets its permissions either way.
ensure_role() {
  local org=$1 name=$2 description=$3 permissions=$4 id
  id=$(role_id "$org" "$name")
  local body
  body=$(printf '{"name":"%s","description":"%s","permissions":%s}' "$name" "$description" "$permissions")
  if [[ -n $id ]]; then
    api PATCH "/api/core/orgs/$org/roles/$id" "$body" "$admin_token"
    expect 200 "update role $name"
  else
    api POST "/api/core/orgs/$org/roles" "$body" "$admin_token"
    expect 201 "create role $name"
    echo "  created role $name"
  fi
}

# role_ids ORG NAME... prints a JSON array of the named roles' IDs.
role_ids() {
  local org=$1
  shift
  api GET "/api/core/orgs/$org/roles" "" "$admin_token"
  expect 200 "list roles"
  query 'json.dumps([next(r["id"] for r in d if r["name"] == n) for n in a])' "$@"
}

# revoke_pending ORG EMAIL revokes any pending invite for the email, so a fresh
# one with the seeded roles can be issued.
revoke_pending() {
  local org=$1 email=$2 id
  api GET "/api/core/orgs/$org/invites" "" "$admin_token"
  expect 200 "list invites"
  for id in $(query '" ".join(i["id"] for i in d if i["email"].lower() == a[0].lower())' "$email"); do
    api DELETE "/api/core/orgs/$org/invites/$id" "" "$admin_token"
    expect 204 "revoke invite for $email"
  done
}

# ensure_member ORG ROLE_IDS_JSON adds the user from the last ensure_user call
# to the organization through an invite, or resets their roles if they are
# already a member.
ensure_member() {
  local org=$1 roles=$2
  api GET "/api/core/orgs/$org/members" "" "$admin_token"
  expect 200 "list members"
  if [[ $(query 'any(m["entity_id"] == a[0] for m in d)' "$entity_id") == True ]]; then
    api PUT "/api/core/orgs/$org/members/$entity_id/roles" "{\"role_ids\":$roles}" "$admin_token"
    expect 200 "set roles for $entity_id"
    return
  fi
  local email
  api GET /api/core/users/@me "" "$token"
  email=$(query 'd["entity"]["email"]')
  revoke_pending "$org" "$email"
  api POST "/api/core/orgs/$org/invites" "$(printf '{"email":"%s","role_ids":%s}' "$email" "$roles")" "$admin_token"
  expect 201 "invite $email"
  local invite_id
  invite_id=$(query 'd["id"]')
  api POST "/api/core/invites/$invite_id/accept" "" "$token"
  expect 200 "accept invite as $email"
  echo "  joined $email"
}

# ensure_invite ORG EMAIL ROLE_IDS_JSON leaves one pending invite for the email.
ensure_invite() {
  local org=$1 email=$2 roles=$3
  api GET "/api/core/orgs/$org/invites" "" "$admin_token"
  expect 200 "list invites"
  if [[ $(query 'any(i["email"].lower() == a[0].lower() for i in d)' "$email") == True ]]; then
    return
  fi
  api POST "/api/core/orgs/$org/invites" "$(printf '{"email":"%s","role_ids":%s}' "$email" "$roles")" "$admin_token"
  # 409 means they already joined, which is fine on a rerun.
  [[ $status == 409 ]] && return
  expect 201 "invite $email"
  echo "  invited $email"
}

# ensure_code ORG ROLE_IDS_JSON leaves one open invite code and sets $code.
ensure_code() {
  local org=$1 roles=$2
  api GET "/api/core/orgs/$org/invite-codes" "" "$admin_token"
  expect 200 "list invite codes"
  code=$(query 'next((c["code"] for c in d if c["expires_at"] is None and c["max_uses"] is None), "")')
  if [[ -n $code ]]; then
    return
  fi
  api POST "/api/core/orgs/$org/invite-codes" "{\"role_ids\":$roles}" "$admin_token"
  expect 201 "create invite code"
  code=$(query 'd["code"]')
  echo "  created invite code $code"
}

for path in /api/auth/ping /api/core/ping; do
  api GET "$path"
  expect 200 "$base_url$path is not ready; start the stack and apply migrations first"
done

ensure_user admin@example.com Admin User
admin_token=$token

ensure_org "Mapache Development" mapache-development
dev=$org_id
ensure_role "$dev" Recruiter "Brings new members onto the team" '["members.invite"]'
enable_flag web.debug mapache-development


ensure_org "Apex GP F1" apex-gp-f1
apex=$org_id

ensure_user bharat@example.com Bharat Kathi
ensure_member "$dev" "$(role_ids "$dev" Admin)"
ensure_member "$apex" "$(role_ids "$apex" Member)"

ensure_user ryan@example.com Ryan Nguyen
ensure_member "$dev" "$(role_ids "$dev" Member Recruiter)"

ensure_user nikunj@example.com Nikunj Parasar
ensure_member "$dev" "$(role_ids "$dev" Member)"

ensure_user william@example.com William Ni
ensure_member "$dev" "$(role_ids "$dev" Member)"
ensure_member "$apex" "$(role_ids "$apex" Member)"

ensure_user andrey@example.com Andrey Otvagin
ensure_member "$dev" "$(role_ids "$dev" Member)"

ensure_user jake@example.com Jake Jurek
ensure_member "$apex" "$(role_ids "$apex" Admin)"

ensure_user anirudh@example.com Anirudh Kumar
ensure_member "$apex" "$(role_ids "$apex" Member)"

ensure_user tien@example.com Tien Nguyen
ensure_member "$apex" "$(role_ids "$apex" Member)"

ensure_user newuser@example.com

ensure_invite "$apex" new.hire@example.com "$(role_ids "$apex" Member)"
ensure_invite "$dev" newuser@example.com "$(role_ids "$dev" Member)"
ensure_code "$dev" "$(role_ids "$dev" Member)"
dev_code=$code

cat <<EOF

Seeded $base_url. Every account's password is "$password".
  admin@example.com    Owner of Mapache Development and Apex GP F1
  bharat@example.com   Admin of Mapache Development, Member of Apex GP F1
  ryan@example.com     Member + Recruiter of Mapache Development
  nikunj@example.com   Member of Mapache Development
  william@example.com  Member of Mapache Development and Apex GP F1
  andrey@example.com   Member of Mapache Development
  jake@example.com     Admin of Apex GP F1
  anirudh@example.com  Member of Apex GP F1
  tien@example.com     Member of Apex GP F1
  newuser@example.com  No profile or organizations, pending invite to Mapache Development
  new.hire@example.com Pending invite to Apex GP F1 (no account)

web.debug is on for Mapache Development.

Invite code for Mapache Development (Member): $dev_code
  $base_url/join#$dev_code
EOF
