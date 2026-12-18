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
# one (with a token we know) can be issued.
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
  local invite_token
  invite_token=$(query 'd["token"]')
  api POST /api/core/invites/accept "{\"token\":\"$invite_token\"}" "$token"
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
  expect 201 "invite $email"
  echo "  invited $email"
}

# ensure_vehicle ORG NAME SLUG DESCRIPTION [archived] creates the vehicle if no
# vehicle has that slug, archives or unarchives it to match, and leaves its ID
# in $vehicle_id.
ensure_vehicle() {
  local org=$1 name=$2 slug=$3 description=$4 state=${5:-active}
  api GET "/api/core/orgs/$org/vehicles" "" "$admin_token"
  expect 200 "list vehicles"
  vehicle_id=$(query 'next((v["id"] for v in d if v["slug"] == a[0]), "")' "$slug")
  if [[ -z $vehicle_id ]]; then
    api POST "/api/core/orgs/$org/vehicles" "$(printf '{"name":"%s","slug":"%s","description":"%s"}' "$name" "$slug" "$description")" "$admin_token"
    expect 201 "create vehicle $name"
    vehicle_id=$(query 'd["id"]')
    echo "  created vehicle $name"
  fi
  if [[ $state == archived ]]; then
    api POST "/api/core/orgs/$org/vehicles/$vehicle_id/archive" "" "$admin_token"
  else
    api POST "/api/core/orgs/$org/vehicles/$vehicle_id/unarchive" "" "$admin_token"
  fi
  expect 200 "set $name to $state"
}

# set_default_vehicle ORG VEHICLE_ID
set_default_vehicle() {
  api PATCH "/api/core/orgs/$1" "{\"default_vehicle_id\":\"$2\"}" "$admin_token"
  expect 200 "set the default vehicle"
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

ensure_vehicle "$dev" GR24 gr24 "2024 season car" archived
ensure_vehicle "$dev" GR25 gr25 "2025 season car"
ensure_vehicle "$dev" GR26 gr26 "2026 season car"
set_default_vehicle "$dev" "$vehicle_id"

ensure_org "Apex GP F1" apex-gp-f1
apex=$org_id
ensure_vehicle "$apex" "AGP-01 Car 7" car-7 "Race car, chassis 01"
set_default_vehicle "$apex" "$vehicle_id"
ensure_vehicle "$apex" "AGP-02 Car 14" car-14 "Race car, chassis 02"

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
  newuser@example.com  No profile and no organizations
  new.hire@example.com Pending invite to Apex GP F1 (no account)

Vehicles:
  Mapache Development  GR26 (default), GR25, GR24 (archived)
  Apex GP F1           AGP-01 Car 7 (default), AGP-02 Car 14
EOF
