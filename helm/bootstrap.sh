#!/usr/bin/env bash
# One-time bootstrap for time-tells in the k3s cluster. Run it yourself, interactively.
#  - creates (or re-passwords) the Postgres role + database on the shared postgres-0
#  - writes helm/sealed-secret.yaml (SealedSecret time-tells-secret)
# Safe to re-run: it rotates the DB password and all secrets consistently.
# No secret is put on a command line, printed, or written to disk unsealed.
# It applies nothing to the cluster; the next commands are printed at the end.
set -euo pipefail

CTX=default
NS=default
RELEASE=time-tells
DB_USER=${DB_USER:-timetells}
DB_NAME=${DB_NAME:-timetells}
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
OUT="$ROOT/helm/sealed-secret.yaml"

for cmd in kubectl kubeseal openssl; do
  command -v "$cmd" >/dev/null || { echo "missing required command: $cmd" >&2; exit 1; }
done

echo "Context: $CTX  namespace: $NS  release: $RELEASE"
echo "Cluster: $(kubectl --context "$CTX" config view --minify -o jsonpath='{.clusters[0].cluster.server}')"
read -rp "Continue? [y/N] " ans
[[ $ans == [yY] ]] || { echo "aborted"; exit 1; }

read -rsp "Keycloak client secret (hidden): " OIDC_SECRET
echo
[[ -n $OIDC_SECRET ]] || { echo "empty client secret, aborting" >&2; exit 1; }

# hex: safe inside DATABASE_URL without escaping
DB_PASSWORD=$(openssl rand -hex 32)
SESSION_SECRET=$(openssl rand -hex 32)

echo "On $NS/postgres-0: create role '$DB_USER' (LOGIN) if missing and set its password;"
echo "                   create database '$DB_NAME' owned by '$DB_USER' if missing. Nothing else."
# SQL (incl. password) goes via stdin, never argv.
kubectl --context "$CTX" -n "$NS" exec -i postgres-0 -- psql -U postgres -v ON_ERROR_STOP=1 -q <<SQL
\set db_user '$DB_USER'
\set db_name '$DB_NAME'
\set db_pw '$DB_PASSWORD'
SELECT format('CREATE ROLE %I LOGIN', :'db_user')
  WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'db_user') \gexec
SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'db_user', :'db_pw') \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'db_name', :'db_user')
  WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'db_name') \gexec
SQL
echo "Database ready."

# Secret values reach kubectl via stdin (env file), the plain Secret only lives in the pipe.
# sealed-secrets controller in this cluster is kube-system/sealed-secrets-controller = kubeseal defaults.
kubectl create secret generic "$RELEASE-secret" -n "$NS" --from-env-file=/dev/stdin --dry-run=client -o yaml <<ENV |
database-url=postgres://$DB_USER:$DB_PASSWORD@postgres.default.svc.cluster.local:5432/$DB_NAME?sslmode=disable
oidc-client-secret=$OIDC_SECRET
session-secret=$SESSION_SECRET
ENV
  kubeseal --context "$CTX" -n "$NS" --format yaml >"$OUT.tmp"
mv "$OUT.tmp" "$OUT"
echo "Wrote $OUT"

cat <<NEXT

Next steps:
  kubectl --context $CTX -n $NS apply -f helm/sealed-secret.yaml
  helm --kube-context $CTX upgrade --install $RELEASE ./helm -n $NS
NEXT
