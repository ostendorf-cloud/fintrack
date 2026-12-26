# cashflut

The Cashflut API server and web app.

**Homepage:** <https://github.com/ostendorf-cloud/cashflut>

The chart installs the API server and the web app, each as a Deployment with a Service, and runs the database migration as a Job before an install and before an upgrade. Both probes are on, the containers are hardened by default, and the chart can create Ingresses or Gateway API HTTPRoutes, ServiceAccounts and NetworkPolicies. It installs no database and no sign-in provider: you need a PostgreSQL 18 database with the two roles of Cashflut and an OpenID Connect client. The documentation site has an image of its own and is not part of the chart.

Create the four Secrets first. The values name them, and the chart never holds their content. The server connects as the role `cashflut_app`, the migration as the owner of the database:

```sh
kubectl --namespace cashflut create secret generic cashflut-database \
  --from-literal=url='postgres://cashflut_app:PASSWORD@db.example.com:5432/cashflut?sslmode=verify-full'
kubectl --namespace cashflut create secret generic cashflut-database-owner \
  --from-literal=url='postgres://cashflut:PASSWORD@db.example.com:5432/cashflut?sslmode=verify-full'
kubectl --namespace cashflut create secret generic cashflut-oidc --from-literal=clientSecret=CLIENT_SECRET
kubectl --namespace cashflut create secret generic cashflut-key --from-literal=key="$(openssl rand -base64 32)"
```

Install it from the OCI registry. `<version>` is the number of a [release](https://github.com/ostendorf-cloud/cashflut/releases) without the `v`:

```sh
helm install cashflut oci://ghcr.io/ostendorf-cloud/charts/cashflut --version <version> \
  --namespace cashflut --values my-values.yaml
helm test cashflut --namespace cashflut
```

The file `ci/minimal-values.yaml` shows the values an install needs. The API answers on port 8080 and serves its metrics on port 9090, which the Service does not expose. Set `networkPolicyMetricsFrom` to let a scraper reach them.

An Ingress, gateway or proxy in front of the API has to let request bodies of 11 MiB through. Many controllers have a lower limit by default.

The addresses `publicUrl` and `appUrl` must be on the same site, such as `api.example.com` and `app.example.com`: the browser does not send the session cookie to a server on another site. Settings without a value of their own, such as the `OTEL_*` variables of OpenTelemetry, go into `api.extraEnv`.

## Source Code

* <https://github.com/ostendorf-cloud/cashflut>

## Requirements

Kubernetes: `>=1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| additionalAnnotations | object | `{}` | Annotations added to the metadata of every resource and of the pods. An annotation of the pod or resource wins on the same key. |
| additionalLabels | object | `{}` | Labels added to the metadata of every resource and of the pods. A label of the pod or of the chart wins on the same key. |
| api.affinity | object | `{}` | Affinity of the pod. |
| api.aiDailyTokens | string | `""` | Tokens a day for the whole installation, 10000 to 1000000000 (`CASHFLUT_AI_DAILY_TOKENS`). Required with `api.aiUrl`. |
| api.aiModel | string | `""` | Name of the model (`CASHFLUT_AI_MODEL`). Required with `api.aiUrl`. |
| api.aiTokenSecretKey | string | `"token"` | Key in that Secret. |
| api.aiTokenSecretName | string | `""` | Name of an existing Secret that holds the token of the server (`CASHFLUT_AI_TOKEN`). Empty sends none. |
| api.aiUrl | string | `""` | Address of an OpenAI-compatible server, before `/chat/completions` (`CASHFLUT_AI_URL`). It switches the category suggestions and the questions on. Empty asks no model. |
| api.allowedEmails | list | `[]` | E-mail addresses that may sign in (`CASHFLUT_ALLOWED_EMAILS`). Required. |
| api.allowedHosts | list | `[]` | Host names the API answers to besides the one of `publicUrl` (`CASHFLUT_ALLOWED_HOSTS`). |
| api.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the role `cashflut_app` (`CASHFLUT_DATABASE_URL`). Required. |
| api.encryptionKeySecretKey | string | `"key"` | Key in that Secret. |
| api.encryptionKeySecretName | string | `""` | Name of the existing Secret that holds the encryption key (`CASHFLUT_SECRETS_ENCRYPTION_KEY`), 32 random bytes in base64. Required. |
| api.extraEnv | list | `[]` | More environment variables of the server, in the form of a container `env` list. An entry may use `valueFrom`. Settings without a value of their own go here, such as `CASHFLUT_ENABLEBANKING_URL`, `CASHFLUT_DB_WAIT` and the `OTEL_*` variables of OpenTelemetry. |
| api.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| api.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| api.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| api.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| api.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `api.ingressHost`. |
| api.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| api.imageDigest | string | `""` | Digest of the API image, for example `sha256:...`. It replaces the tag. |
| api.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the API image. |
| api.imageRepository | string | `"ghcr.io/ostendorf-cloud/cashflut-api"` | Repository of the API image. |
| api.imageTag | string | `""` | Tag of the API image. Empty means the `appVersion` of the chart. |
| api.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. The Ingress has to let request bodies of 11 MiB through, so raise a lower limit of your controller here. |
| api.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| api.ingressEnabled | bool | `false` | Create an Ingress. It needs `api.ingressHost`. |
| api.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| api.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. Everything a browser calls on the server is below `/v1`, so with `/v1` the API and the web app can share one host. |
| api.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| api.logLevel | string | `"info"` | Log level: `debug`, `info`, `warn` or `error` (`CASHFLUT_LOG_LEVEL`). The migration uses it too. |
| api.nodeSelector | object | `{}` | Node selector of the pod. |
| api.oidcClientId | string | `""` | Client ID at the provider (`CASHFLUT_OIDC_CLIENT_ID`). Required. Its redirect URI is `publicUrl` plus `/v1/auth/callback`. |
| api.oidcClientSecretKey | string | `"clientSecret"` | Key in that Secret. |
| api.oidcClientSecretName | string | `""` | Name of the existing Secret that holds the client secret of the provider (`CASHFLUT_OIDC_CLIENT_SECRET`). Required. |
| api.oidcIssuer | string | `""` | Issuer of the OpenID Connect provider, with `https` (`CASHFLUT_OIDC_ISSUER`). Required. |
| api.podAnnotations | object | `{}` | Annotations of the pod. |
| api.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| api.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| api.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| api.replicaCount | int | `1` | Number of API pods. The state is in the database, so more than one works. The rate limits count per pod. |
| api.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| api.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| api.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| api.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| api.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| api.serviceAnnotations | object | `{}` | Annotations of the Service. |
| api.servicePort | int | `8080` | Port of the Service of the API. |
| api.serviceType | string | `"ClusterIP"` | Type of the Service. |
| api.sessionTtl | string | `""` | Lifetime of a session, for example `24h` (`CASHFLUT_SESSION_TTL`). Empty uses the default of the server, 7 days. |
| api.shutdownDrainSeconds | int | `5` | Seconds the server waits between failing `/readyz` and closing the listener (`CASHFLUT_SHUTDOWN_DRAIN_DELAY`), 0 to 60. The pod gets this plus 30 seconds to stop. |
| api.tolerations | list | `[]` | Tolerations of the pod. |
| api.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| api.trustedProxyHeader | string | `""` | Header in which a trusted proxy sends the address of the client, for example `X-Forwarded-For` (`CASHFLUT_TRUSTED_PROXY_HEADER`). Empty uses the address of the connection. |
| api.vapidPrivateKeySecretKey | string | `"privateKey"` | Key in that Secret. |
| api.vapidPrivateKeySecretName | string | `""` | Name of the existing Secret that holds the private VAPID key (`CASHFLUT_VAPID_PRIVATE_KEY`). Required with `api.vapidPublicKey`. |
| api.vapidPublicKey | string | `""` | Public VAPID key in base64url (`CASHFLUT_VAPID_PUBLIC_KEY`). It switches notifications on. Empty sends none. |
| api.vapidSubject | string | `""` | Sender of the notifications, a `mailto:` or `https://` address (`CASHFLUT_VAPID_SUBJECT`). Required with `api.vapidPublicKey`. |
| app.affinity | object | `{}` | Affinity of the pod. |
| app.behindTlsProxy | bool | `true` | A proxy in front of the web app ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| app.extraEnv | list | `[]` | More environment variables of the web app container, in the form of a container `env` list. |
| app.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| app.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| app.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| app.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| app.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `app.ingressHost`. |
| app.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| app.imageDigest | string | `""` | Digest of the web app image, for example `sha256:...`. It replaces the tag. |
| app.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the web app image. |
| app.imageRepository | string | `"ghcr.io/ostendorf-cloud/cashflut-app"` | Repository of the web app image. |
| app.imageTag | string | `""` | Tag of the web app image. Empty means the `appVersion` of the chart. |
| app.imprintUrl | string | `""` | Address of the imprint, which the web app links. Empty means no link. |
| app.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| app.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| app.ingressEnabled | bool | `false` | Create an Ingress. It needs `app.ingressHost`. |
| app.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| app.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. The address of the web app (`appUrl`) has no path, so keep `/`. |
| app.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| app.nodeSelector | object | `{}` | Node selector of the pod. |
| app.podAnnotations | object | `{}` | Annotations of the pod. |
| app.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| app.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| app.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| app.privacyUrl | string | `""` | Address of the privacy notice, which the web app links. Empty means no link. |
| app.replicaCount | int | `1` | Number of web app pods. |
| app.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| app.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| app.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| app.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| app.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| app.serviceAnnotations | object | `{}` | Annotations of the Service. |
| app.servicePort | int | `8080` | Port of the Service of the web app. |
| app.serviceType | string | `"ClusterIP"` | Type of the Service. |
| app.tolerations | list | `[]` | Tolerations of the pod. |
| app.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| appUrl | string | `""` | Address of the web app (`CASHFLUT_APP_URL`), with `https` and without a path. Empty means `https://` plus `app.ingressHost`. It must be on the same site as `publicUrl`, because the session cookie is a `__Host-` cookie with `SameSite=Lax`. |
| fullnameOverride | string | `""` | Replaces the base name of every resource. |
| imagePullSecrets | list | `[]` | Names of existing image pull Secrets, for example `[{name: registry-pull}]`. |
| migrate.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| migrate.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the owner of the database (`CASHFLUT_MIGRATE_DATABASE_URL`). Required. |
| migrate.deadlineSeconds | int | `240` | Seconds the Job may run. Keep it below the timeout of Helm, which is 5 minutes by default. |
| migrate.extraEnv | list | `[]` | More environment variables of the migration, in the form of a container `env` list, for example `CASHFLUT_DB_WAIT`. |
| migrate.resources | object | `{}` | Resource requests and limits of the container of the Job. |
| nameOverride | string | `""` | Replaces the chart name in resource names. |
| networkPolicyEnabled | bool | `false` | Create a NetworkPolicy for the API and one for the web app. They limit ingress only. |
| networkPolicyIngressFrom | list | `[]` | Peers that may reach the HTTP port, in the form of `NetworkPolicy` `from` entries. Empty allows every source. |
| networkPolicyMetricsFrom | list | `[]` | Peers that may reach the metrics port of the API, in the form of `NetworkPolicy` `from` entries. Empty creates no rule for the port, so no source may reach it. |
| publicUrl | string | `""` | Address of the API as browsers reach it (`CASHFLUT_PUBLIC_URL`), with `https` and without a path. Empty means `https://` plus `api.ingressHost`. It must be on the same site as `appUrl`, because the session cookie is a `__Host-` cookie with `SameSite=Lax`. |
