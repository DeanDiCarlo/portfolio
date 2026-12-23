# Local dashboard and alert preview

This local preview uses synthetic metrics shaped like the Go history API's reviewed signals. It stores a 30-minute fixture in a temporary Prometheus database. Grafana requires a local password and listens on `127.0.0.1:3301`. Prometheus has no host port. The preview uses no Vercel or Grafana Cloud account.

## Open the dashboard

From the repository root with Docker Compose and Bash, enter a password used only for this local preview.

```sh
read -rsp "Local Grafana password: " GRAFANA_LOCAL_PASSWORD
printf '\n'
export GRAFANA_LOCAL_PASSWORD
docker compose -f ops/observability/compose.yaml up -d
```

Open [Portfolio operations](http://127.0.0.1:3301/d/portfolio-synthetic/portfolio-operations-synthetic) and sign in as `admin`. The selected range covers the last 45 minutes. Restart Prometheus to reseed the fixture if the data has aged out.

```sh
docker compose -f ops/observability/compose.yaml restart prometheus
```

| Panel | What to check |
| --- | --- |
| HTTP request rate | The steady part of the sample reaches 12 requests per minute, or 0.2 per second. The requests return HTTP 200 in the failure window too. |
| HTTP p95 latency | The estimated latency rises from about 24 ms to 71 ms during the synthetic reader failure, then returns to about 24 ms. |
| History results | Reader errors rise in the middle of the chart while available results fall. The reader recovers before the fixture ends. |
| Age of latest request sample | Sample age grows after the last point. The chart goes blank when the last sample leaves the Prometheus lookback window. Blank means unknown. |

## Exercise the alert

```sh
docker compose -f ops/observability/compose.yaml run --rm --no-deps \
  --entrypoint /bin/promtool prometheus test rules /etc/portfolio/alerts.test.yaml
```

The [warning rule](../ops/observability/prometheus/alerts.yaml) uses a five-minute estimated increase of at least three reader errors and a two-minute hold. The [tests](../ops/observability/prometheus/alerts.test.yaml) cover the hold, firing, recovery, unconfigured history, zero errors, data from another service, and absent data. The scenario keeps HTTP responses at 200 while the reader fails. This rule uses local test thresholds. A missing metric leaves the rule inactive and cannot establish recovery or site uptime. No notification destination is configured.

Stop the stack when finished. Container data is temporary.

```sh
docker compose -f ops/observability/compose.yaml down
unset GRAFANA_LOCAL_PASSWORD
```

## Hosted acceptance

The [dashboard JSON](../ops/observability/grafana/dashboards/portfolio.json) selects the local synthetic data source. Before adapting it to a protected preview, verify metric names, label mapping, histogram representation, and writer identity with observed OTLP ingestion. Remaining checks include metric reconciliation, secure trace and log correlation, backend access and quota usage, and alert delivery behavior. See [private observability acceptance](observability.md#acceptance).
