# Kubernetes deployment

The example runs one unprivileged, read-only container and a ClusterIP Service. PostgreSQL, ingress, DNS, network policy, TLS and Flux wiring belong to the cluster repository. Replace the moving image tag with the reviewed image digest before deployment.

Create a Secret named `feedback` in the chosen namespace using your secret-management workflow. Required keys are `DATABASE_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `ADMIN_EMAILS`, `WEBHOOK_ENCRYPTION_KEY` and `FARO_COLLECTOR_URL`. Do not commit a populated Secret. `DATABASE_URL` should use a dedicated role, TLS and the appropriate CA for the database. Grant that role permission to migrate its own schema.

For email, add `RESEND_API_KEY` and `EMAIL_FROM` to the Secret. Verify the sending domain in Resend before enabling, for example `feedback@nerdswhofish.com`. With no API key the queue and worker stay disabled. All replicas share the email outbox and database rate gate. Inspect terminal `email_outbox` outcomes and `email_attempts` when delivery fails. Restoring a database backup can restore pending notifications, so review queue state and Resend delivery history before enabling a restored worker.

Prometheus is optional. Set `METRICS_ADDR=:9090` only when a private scraper is configured, expose a separate named container port, and allow that port solely from monitoring workloads with a NetworkPolicy. Keep it out of public Service and Ingress routes. The public listener never serves metrics. A colocated scraper can instead use `127.0.0.1:9090`.

The example ConfigMap uses the same in-cluster Alloy receiver as the Feedback deployment in Flux, `http://grafana-k8s-monitoring-alloy-receiver.observability.svc.cluster.local:4318`. Use the equivalent service in other clusters. Production supports plain HTTP for `.svc`, `.svc.cluster.local`, bare service names and loopback hosts. The example Deployment sets `OTEL_EXPORTER_OTLP_HEADERS` to an empty value, which takes precedence over any value imported from the Secret. When adapting another deployment, clear the effective header setting in the same rollout that switches the endpoint. Confirm both settings before restarting the workload. Alloy can add Kubernetes metadata and forward server telemetry with its own ingestion credentials.

For private IPs, `.cluster.local` names or a short `service.namespace` address such as `http://alloy.monitoring:4318`, set `OTEL_EXPORTER_OTLP_INSECURE=true`. Only case-insensitive `true` enables it. Public DNS suffixes and public IPs remain blocked over HTTP; use the `.svc` form when a namespace collides with a public suffix. See the root README for the complete endpoint policy.

Set `FARO_COLLECTOR_URL` in the Secret to the HTTPS endpoint that the cluster telemetry owner has approved for Feedback. The receiver must accept Faro JSON and forward browser telemetry through the approved OTLP pipeline. In the Flux deployment this URL is supplied by the Feedback Secret. Browsers post to the same-origin `/api/v1/telemetry` endpoint, and Feedback applies its allowlist before forwarding the Faro envelope server-side.

Generate `WEBHOOK_ENCRYPTION_KEY` once from 32 random bytes encoded as base64, persist it alongside database backups, and preserve it through rollout. Changing it makes existing webhook signing secrets unreadable. Back up PostgreSQL and verify a restore before launch.

The binary applies embedded migrations under a PostgreSQL advisory lock before serving. Migrations are forward-only. Test backup and rollback procedures for schema changes; rolling back an image does not undo a database migration. Multiple replicas share sessions and the webhook queue, but key rate limits are per process, so multiply the configured limit by replica count when sizing ingress controls.

During a rollout, a replica that waits five seconds for the migration lock hits PostgreSQL's `lock_timeout`, logs `database migration failed`, and exits before serving HTTP. Kubernetes can restart the container even while the startup probe still has time remaining.

Before changing probe settings, compare the failing pod's log timestamps with the logs and readiness of the pod running the migration. If the restart overlaps that pod's startup and the retry succeeds after that pod becomes ready, lock contention is likely. If the error continues after the migration lock is released, investigate the migration and PostgreSQL logs for a persistent failure. Extending the startup probe does not change the database lock timeout.

Allow outbound connections only to PostgreSQL, Tinyauth, the approved Faro destination, the in-cluster Alloy receiver, `api.resend.com` when enabled and approved public webhook destinations. NetworkPolicy must allow outbound TCP to the Alloy receiver port (normally 4318), scoped to the receiver's namespace and pods, plus cluster DNS resolution. Webhook destinations must resolve to public addresses; private cluster endpoints remain rejected for webhooks. Terminate TLS at the ingress and preserve the application's public origin. Do not use `Remote-*` headers as identity.

## Staging acceptance

After reviewing and applying the manifests in the cluster repo, test `/healthz`, `/readyz`, a real OIDC login, project isolation and a signed webhook. Verify telemetry before opening access.

Record the effective Faro route and staging verification results in [issue #6](https://github.com/NerdsWhoFish/feedback/issues/6) before closing it.

- Confirm the workload's effective OTLP endpoint is the approved Alloy receiver, its OTLP headers are empty for the headerless receiver, and its telemetry egress uses only the approved destinations. Confirm the effective `FARO_COLLECTOR_URL` is approved for Feedback without recording the Secret value.
- Make a representative server request and find its trace in Jaeger and a log in OpenSearch with the same trace ID. Check for exporter failures during the test.
- Submit a bounded synthetic Web Vital through the browser's same-origin endpoint and confirm the approved relay delivers the measurement to Prometheus.
- If `METRICS_ADDR` is enabled, confirm the listener is private and query `feedback_http_requests_total` in Prometheus after the approved scraper collects it.
