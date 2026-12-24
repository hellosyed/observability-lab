# Each part of the lab is the official image plus its config. The files are
# copied, not mounted, so the lab also works with a Docker that can't see this
# folder, such as a remote one.

FROM otel/opentelemetry-collector-contrib:0.167.0@sha256:f563e1c93442c64c14b6922c9ec92ef611b74af509987e17014e685d64f2b8d0 AS otel-collector
COPY otel-collector.yaml /etc/otelcol-contrib/config.yaml

FROM prom/prometheus:v3.17.0@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c AS prometheus
COPY prometheus/ /etc/prometheus/

FROM grafana/loki:3.7.11@sha256:4c86f2ad5003304c8da84d29da2279b04eb999d716f8089c88e4fa4a44b0781e AS loki
COPY loki.yaml /etc/loki/loki.yaml

FROM grafana/tempo:3.1.2@sha256:9864b014568ad47fb5e8aab0a7b177c93fd4c0de73d80b2d7375a17cf0b0a731 AS tempo
COPY tempo.yaml /etc/tempo.yaml

FROM grafana/grafana:13.4.0@sha256:0dcf4655bb133fe9f477dadc16c89b28d3da234b4598221ea693c391ac0d68b2 AS grafana
COPY grafana/datasources.yaml /etc/grafana/provisioning/datasources/lab.yaml
COPY grafana/dashboards.yaml /etc/grafana/provisioning/dashboards/lab.yaml
COPY grafana/dashboards/ /etc/grafana/dashboards/
