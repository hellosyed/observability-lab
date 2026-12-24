# Observability Lab

A small observability stack to break and debug on your own machine: Prometheus, Loki, Tempo, Grafana, an OpenTelemetry Collector, and a tiny web shop that sends metrics, logs and traces.

```bash
make up      # Grafana on http://localhost:13000, no login
make break   # breaks the shop, and doesn't tell you how
make fix     # repairs it
make down    # deletes everything the lab stored
```

You need Docker with Compose 2.26 or later, make and curl. `make test` needs Python 3.9 or later too.

![The Shop dashboard while the alert fires: slow checkouts, latency by service, and a list of bad traces](docs/images/shop.jpg)

## The exercise

`make break` switches on one of three faults at random. An alert fires, and you find the cause with the dashboards, traces and logs: **[docs/exercise.md](docs/exercise.md)**. It takes about ten minutes.

## How the signals are linked

```
load ──> shop ──> stock
             └──> payments

shop, stock, payments ──OTLP──> Collector ──> Prometheus   metrics
                                          ├──> Loki         logs
                                          └──> Tempo        traces
```

| From | To | How |
| --- | --- | --- |
| A latency chart | The trace of one request in it | The OpenTelemetry SDK attaches trace IDs to the histogram as exemplars. Grafana draws them as diamonds |
| A trace | All log lines of that request, from every service | Each log record carries the trace ID, and Loki keeps it as structured metadata |
| A span | The latency of its service | The `service.name` of the span is the `job` label in Prometheus |
| A log line | Its trace | The same trace ID, the other way round |

![A slow checkout as a trace, with buttons for the related logs and the latency of the service](docs/images/trace.jpg)

The links are plain Grafana settings, all in [config/grafana/datasources.yaml](config/grafana/datasources.yaml). Copy them into your own setup and adjust the label names.

## What is in it

```
app/                    The shop: one small Go program that plays every service
config/                 One file or folder per tool, and the Dockerfile that pins the versions
  prometheus/rules.yml    The alert. Its unit tests are next to it
  grafana/dashboards/     Shop, and Telemetry pipeline for when data is missing
test/e2e.py             make test
compose.yaml            Services, ports and memory limits
```

Set these as environment variables or in a `.env` file:

| Variable | Default | |
| --- | --- | --- |
| `GRAFANA_PORT` | `13000` | |
| `SHOP_PORT` | `18000` | |
| `CHECKOUTS_PER_SECOND` | `5` | At most 100 |

Only these two ports are open, and only on your own machine. Prometheus, Loki and Tempo are reached through Grafana. After a change in `config/` or `app/`, run `make up` again.

## Memory

The lab used **640 MB** after ten minutes, and up to 850 MB in a longer session with several tests and open dashboards. This is what `docker stats` showed after those ten minutes, on an Apple Silicon Mac with a 4 GB Docker VM:

| Container | Used | Limit |
| --- | --- | --- |
| Grafana | 278 MB | 448 MB |
| Tempo | 120 MB | 300 MB |
| Collector | 77 MB | 200 MB |
| Prometheus | 64 MB | 256 MB |
| Loki | 62 MB | 256 MB |
| Shop, stock, payments and load | 40 MB | 4 x 64 MB |

All limits together are 1.7 GB, so it can't use more than that. `make memory` shows the numbers on your machine. The images need about 2.5 GB of disk, most of it for Grafana, and stay after `make down`.

## What the test checks

`make test` runs against the lab you started and takes about two minutes. It talks to Grafana and the shop only:

- Metrics and logs arrive from all three services, and one trace covers all three.
- Every link in the table above works. The test reads the links from Grafana's settings and follows them, so it fails if you break one.
- Each fault leaves its evidence in the traces, and the alert fires and stops.
- Every panel of both dashboards has data.

It doesn't click through Grafana's pages. CI runs the same three commands, `make up`, `make test` and `make down`, on every push.

## Limits

- This is for learning, not for production. Everything runs as a single copy, there is no login, and `make down` deletes all data.
- The database and the card network are pauses in the code. The faults are switched on by a header that the shop passes on.
- The alert shows in Grafana and goes nowhere else. There is no Alertmanager.
- Every trace is kept. A real system would sample them, and then some links lead nowhere.
- There is no Kubernetes in it.

## Similar projects

- [grafana/docker-otel-lgtm](https://github.com/grafana/docker-otel-lgtm) puts the same kind of stack in one container. Use it if you want a backend for your own app and nothing else.
- [OpenTelemetry Demo](https://github.com/open-telemetry/opentelemetry-demo) is a full web shop in many languages, with many more faults to switch on. Its docs ask for 6 GB of memory, or about 3 GB for the minimal mode.
- [grafana/intro-to-mltp](https://github.com/grafana/intro-to-mltp) is Grafana's own tour, with profiles as well.

This one is small enough to read in one sitting, has a fault to hunt instead of a tour, and has a test for the links.

## License

[Apache-2.0](LICENSE)
