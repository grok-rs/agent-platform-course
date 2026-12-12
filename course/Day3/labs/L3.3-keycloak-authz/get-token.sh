#!/usr/bin/env bash
# Print an access token. Usage: ./get-token.sh alice|bob|agent-svc     (Keycloak through the Platform ingress)
# alice and bob use the LAB-ONLY password grant of client course-cli; agent-svc uses client_credentials.
set -euo pipefail
KC="${KC:-http://keycloak.localhost:8080}"
sec() { kubectl -n keycloak get secret course-realm-secrets -o "jsonpath={.data.$1}" | base64 -d; }
U="${1:?alice|bob|agent-svc}"
T="$KC/realms/course/protocol/openid-connect/token"
case "$U" in
  alice|bob) curl -sS "$T" -d grant_type=password -d client_id=course-cli -d username="$U" --data-urlencode password="$(sec "${U^^}_PASSWORD")" | jq -r .access_token ;;
  agent-svc) curl -sS "$T" -d grant_type=client_credentials -d client_id=agent-svc --data-urlencode client_secret="$(sec AGENT_SVC_CLIENT_SECRET)" | jq -r .access_token ;;
  *) echo "unknown user $U" >&2; exit 2 ;;
esac
