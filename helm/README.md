# time-tells Helm chart

Deploys Time Tells as one container (Go backend that also serves the Vue SPA) with a Deployment,
Service, ServiceAccount and an Ingress for `https://history.oglimmer.com`.

## Prerequisites

- k3s with Traefik (default ingress class) and cert-manager with the ClusterIssuer `oglimmer-com-dns`.
- Sealed Secrets controller in the cluster and the `kubeseal` CLI.
- A Postgres database `timetells` with user `timetells` (the app creates its tables on start).
- The image `ghcr.io/oglimmer/time-tells:latest`.

## Secret

The chart does not create the Secret. It reads these keys from the Secret `<release-name>-secret`
(`time-tells-secret` for release `time-tells`):

| Key | Env var | Value |
|---|---|---|
| `database-url` | `DATABASE_URL` | `postgres://timetells:<pw>@postgres.default.svc.cluster.local:5432/timetells?sslmode=disable` |
| `oidc-client-secret` | `OIDC_CLIENT_SECRET` | Client secret of the Keycloak client `time-tells` |
| `session-secret` | `SESSION_SECRET` | `openssl rand -hex 32` (changing it logs everyone out) |

Create it as a SealedSecret (the plain Secret never touches the disk):

```sh
kubectl --context default -n default create secret generic time-tells-secret \
  --from-literal=database-url='postgres://timetells:<pw>@postgres.default.svc.cluster.local:5432/timetells?sslmode=disable' \
  --from-literal=oidc-client-secret='<client secret from Keycloak>' \
  --from-literal=session-secret="$(openssl rand -hex 32)" \
  --dry-run=client -o yaml | kubeseal --context default -n default --format yaml > helm/sealed-secret.yaml
kubectl --context default -n default apply -f helm/sealed-secret.yaml
```

`.gitignore` ignores `*-secret.yaml` files that do not start with `sealed-`, so a plain Secret cannot be committed by accident.

## Keycloak client

In the realm of `oidc.issuer` (default `https://id.oglimmer.de/realms/status-tacos`):

- Client ID `time-tells`, client authentication on (confidential client), standard flow on.
- Valid redirect URI: `https://history.oglimmer.com/auth/callback`
- Web origin: `https://history.oglimmer.com`

The realm is shared with other apps, so set `allowedEmails` in the values. Only these accounts
(with a verified email) may log in; an empty list lets every account of the realm in.

```yaml
allowedEmails:
  - me@example.com
```

## Deploy

```sh
helm --kube-context default upgrade --install time-tells ./helm -n default
```

## Notes

- Image uploads are up to 10 MB. Traefik has no default request body limit, so no ingress setting is needed.
- The root filesystem is read-only. The app writes no files: uploads are capped at 10 MB and stay in memory.
