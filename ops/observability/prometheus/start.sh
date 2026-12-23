#!/bin/sh
set -eu

# Seed 30 minutes ending at startup. All counts describe synthetic history GETs.
now=$(date +%s)
available=0
errors=0
{
  for minute in $(seq 0 30); do
    at=$((now - (30 - minute) * 60))
    failures=0
    if [ "$minute" -ge 10 ] && [ "$minute" -lt 19 ]; then
      failures=4
    fi
    available=$((available + 12 - failures))
    errors=$((errors + failures))
    count=$((available + errors))
    http='job="portfolio-api",http_request_method="GET",http_response_status_code="200",http_route="/api/v1/projects/{slug}/history",portfolio_request_outcome="success"'
    printf 'http_server_request_duration_seconds_count{%s} %s %s\n' "$http" "$count" "$at"
    for bound in 0.005 0.01 0.025 0.05 0.075 0.1 0.25 0.5 0.75 1 2.5 5 7.5 10 +Inf; do
      case "$bound" in
        0.005|0.01) bucket=0 ;;
        0.025|0.05) bucket=$available ;;
        *) bucket=$count ;;
      esac
      printf 'http_server_request_duration_seconds_bucket{%s,le="%s"} %s %s\n' "$http" "$bound" "$bucket" "$at"
    done
    printf 'portfolio_history_results_total{job="portfolio-api",portfolio_history_outcome="available"} %s %s\n' "$available" "$at"
    printf 'portfolio_history_results_total{job="portfolio-api",portfolio_history_outcome="reader_error"} %s %s\n' "$errors" "$at"
  done
  printf '# EOF\n'
} > /tmp/portfolio-fixture.om

promtool tsdb create-blocks-from openmetrics /tmp/portfolio-fixture.om /prometheus
exec prometheus --config.file=/etc/portfolio/prometheus.yaml --storage.tsdb.path=/prometheus
