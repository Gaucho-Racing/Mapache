#!/usr/bin/env bash
# Seeds the local dev stack through the gateway, so seeded data goes through
# the same rules as real data. Safe to rerun: existing accounts are reused.
#   SEED_BASE_URL  gateway to seed (default http://localhost:10310)
set -euo pipefail

base_url=${SEED_BASE_URL:-http://localhost:10310}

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

# field NAME reads a field from the last response, unwrapping the gateway envelope.
field() {
  python3 -c 'import json, sys
body = json.loads(sys.argv[1])
print(body.get("data", body)[sys.argv[2]])' "$response" "$1"
}

fail() {
  echo "seed: $1 (status $status): $response" >&2
  exit 1
}

# ensure_user EMAIL PASSWORD FIRST LAST registers the account if needed, saves
# its profile, and leaves its access token in $token.
ensure_user() {
  local email=$1 password=$2 first=$3 last=$4
  local credentials
  credentials=$(printf '{"email":"%s","password":"%s"}' "$email" "$password")

  api POST /api/auth/register "$credentials"
  case $status in
    201) echo "created $email" ;;
    409) echo "found $email" ;;
    *) fail "register $email" ;;
  esac

  api POST /api/auth/login "$credentials"
  [[ $status == 200 ]] || fail "log in as $email (did its password change?)"
  token=$(field access_token)

  api PUT /api/core/users/@me "$(printf '{"first_name":"%s","last_name":"%s"}' "$first" "$last")" "$token"
  [[ $status == 200 ]] || fail "save profile for $email"
}

for path in /api/auth/ping /api/core/ping; do
  api GET "$path"
  [[ $status == 200 ]] || fail "$base_url$path is not ready; start the stack and apply migrations first"
done

ensure_user admin@example.com password Admin User

cat <<EOF

Seeded $base_url
  admin@example.com / password
EOF
