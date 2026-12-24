# Changelog

Notable changes are listed here, in the style of [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- A lab on Docker Compose: Prometheus, Loki, Tempo, Grafana and an OpenTelemetry Collector, with pinned images and memory limits.
- A small web shop in Go that sends metrics, logs and traces, with three faults to switch on.
- Links from metrics to traces, from traces to logs and metrics, and from logs back to traces.
- Two dashboards, one alert, and an exercise.
- `make test`, which follows the links and checks every panel, the alert and the faults.

[Unreleased]: https://github.com/hellosyed/observability-lab/commits/main
