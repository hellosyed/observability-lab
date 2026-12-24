#!/usr/bin/env python3
"""Checks a running lab from the outside, through Grafana only.

It reads the links between the signals from Grafana's own data sources and
follows them the way a click in Grafana would, so a broken link fails the test.
"""

import json
import os
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

GRAFANA = os.environ.get("GRAFANA", "http://127.0.0.1:13000")
SHOP = os.environ.get("SHOP", "http://127.0.0.1:18000")
SERVICES = {"shop", "stock", "payments"}
CART = {"items": ["mug", "tent", "rope"], "card": "amex"}

# What an engineer would find in the traces for each fault, and nowhere in a healthy lab
EVIDENCE = {
    "expired-cert": '{resource.service.name = "payments" && name = "authorize card" && span.card.network = "amex" && status = error}',
    "slow-query": '{span.cart.products = "tent"} && {resource.service.name = "stock" && name = "UPDATE stock" && span.db.rows_scanned > 1000000 && duration > 600ms}',
    "chatty-shop": '{resource.service.name = "stock" && name = "POST /reserve"} | count() > 5',
}
FIRING = 'ALERTS{alertname="CheckoutUnhealthy", alertstate="firing"}'


class NotYet(Exception):
    """Something that may still arrive."""


def request(url, body=None, method=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(url, data, {"Content-Type": "application/json"}, method=method)
    with urllib.request.urlopen(req, timeout=20) as res:
        return res.read().decode(), res.headers


def get(path, **params):
    query = "?" + urllib.parse.urlencode(params) if params else ""
    return json.loads(request(GRAFANA + path + query)[0])


def proxy(uid, path, **params):
    return get(f"/api/datasources/proxy/uid/{uid}{path}", **params)


def eventually(what, check, timeout=60):
    """Repeats a check until it returns something, and fails with the last reason."""
    start = time.monotonic()
    reason = "nothing found"
    while time.monotonic() - start < timeout:
        try:
            if result := check():
                print(f"ok    {what} ({time.monotonic() - start:.0f}s)", flush=True)
                return result
        except (NotYet, urllib.error.URLError, TimeoutError) as err:
            reason = str(err)
        time.sleep(1)
    sys.exit(f"FAIL  {what}: {reason} after {timeout}s")


def promql(expr):
    return proxy("prometheus", "/api/v1/query", query=expr)["data"]["result"]


def trace_services(uid, trace_id):
    """The services that have a span in the trace, empty as long as there is no trace."""
    try:
        trace = proxy(uid, f"/api/v2/traces/{trace_id}")["trace"]
    except urllib.error.HTTPError as err:
        raise NotYet(f"trace {trace_id}: {err}") from err
    return {
        attr["value"]["stringValue"]
        for batch in trace.get("resourceSpans", [])
        for attr in batch["resource"]["attributes"]
        if attr["key"] == "service.name"
    }


def full_trace(uid, trace_id):
    found = trace_services(uid, trace_id)
    if not found >= SERVICES:
        raise NotYet(f"trace {trace_id} has spans from {sorted(found)}")
    return trace_id


def logql(uid, query):
    now = time.time_ns()
    data = proxy(uid, "/loki/api/v1/query_range", query=query, start=now - 900 * 10**9, end=now, limit=200)
    return [stream["stream"] for stream in data["data"]["result"]]


def search(query, since):
    # Tempo wants whole seconds. The end is in the future so that the newest traces count.
    return proxy("tempo", "/api/search", q=query, start=int(since), end=int(time.time()) + 5, limit=20).get("traces")


def fault(method, name=""):
    request(f"{SHOP}/fault{name and '/' + name}", method=method)


def check_signals():
    def all_services(found):
        if not found >= SERVICES:
            raise NotYet(f"only from {sorted(found)}")
        return found

    rate = "sum by (job) (rate(http_server_request_duration_seconds_count[1m])) > 0"
    eventually("metrics from all three services", lambda: all_services({s["metric"]["job"] for s in promql(rate)}))
    eventually(
        "logs from all three services", lambda: all_services({s["service_name"] for s in logql("loki", '{service_name=~".+"}')})
    )


def check_links():
    links = {uid: get(f"/api/datasources/uid/{uid}")["jsonData"] for uid in ("prometheus", "tempo", "loki")}

    # Metrics to traces
    link = links["prometheus"]["exemplarTraceIdDestinations"][0]

    def exemplar():
        now = time.time()
        query = 'http_server_request_duration_seconds_bucket{job="shop", http_route="/checkout"}'
        data = proxy("prometheus", "/api/v1/query_exemplars", query=query, start=now - 600, end=now)["data"]
        found = [e for series in data for e in series["exemplars"] if link["name"] in e["labels"]]
        return found and max(found, key=lambda e: e["timestamp"])["labels"][link["name"]]

    trace_id = eventually("metric to trace: the latency has an exemplar", exemplar)
    eventually("metric to trace: its trace covers all three services", lambda: full_trace(link["datasourceUid"], trace_id))

    # Traces to logs
    link = links["tempo"]["tracesToLogsV2"]
    query = link["query"].replace("${__trace.traceId}", trace_id)
    if "${" in query:
        sys.exit(f"FAIL  trace to logs: this test can't fill in {query}")

    def trace_logs():
        lines = logql(link["datasourceUid"], query)
        found = {line["service_name"] for line in lines}
        if not found >= SERVICES:
            raise NotYet(f"logs from {sorted(found)}")
        return lines

    lines = eventually("trace to logs: the trace has logs from all three services", trace_logs)

    # Logs to traces
    link = links["loki"]["derivedFields"][0]
    label = next((name for name in lines[0] if re.fullmatch(link["matcherRegex"], name)), None)
    if label is None or link["matcherType"] != "label" or link["url"] != "${__value.raw}":
        sys.exit(f"FAIL  log to trace: no label for {link} in {lines[0]}")
    eventually("log to trace: the log line leads back to the trace", lambda: full_trace(link["datasourceUid"], lines[0][label]))

    # Traces to metrics
    link = links["tempo"]["tracesToMetrics"]
    tag = link["tags"][0]
    query = link["queries"][0]["query"].replace("$__tags", f'{tag["value"]}="stock"')
    if tag["key"] != "service.name" or "$" in query:
        sys.exit(f"FAIL  trace to metrics: this test can't fill in {query}")
    eventually("trace to metrics: the service of a span has a latency", lambda: promql(query))


def check_dashboards():
    """Runs every query of every dashboard the way Grafana does, and wants data."""
    for found in get("/api/search", type="dash-db", tag="lab"):
        dashboard = get(f"/api/dashboards/uid/{found['uid']}")["dashboard"]
        for panel in dashboard["panels"]:

            def data(panel=panel):
                queries = [{**t, "intervalMs": 5000, "maxDataPoints": 200} for t in panel["targets"]]
                body = {"queries": queries, "from": "now-15m", "to": "now"}
                try:
                    results = json.loads(request(GRAFANA + "/api/ds/query", body)[0])["results"]
                except urllib.error.HTTPError as err:
                    raise NotYet(err.read().decode()) from err
                for ref, result in results.items():
                    if result.get("error"):
                        raise NotYet(f"query {ref}: {result['error']}")
                    if not any(values for frame in result["frames"] for values in frame["data"]["values"]):
                        raise NotYet(f"query {ref} has no data")
                return True

            eventually(f"dashboard {dashboard['title']}: {panel['title']}", data)


def check_faults():
    if promql(FIRING):
        sys.exit("FAIL  the alert fires before anything is broken: run make fix and wait a minute")
    print("ok    the alert is quiet while the shop is healthy", flush=True)
    try:
        for number, (name, evidence) in enumerate(EVIDENCE.items()):
            fault("PUT", name)
            # Requests that began before the switch must not count.
            time.sleep(1)
            since = time.time()
            if number == 0:
                eventually(f"fault {name}: the alert fires", lambda: promql(FIRING), timeout=90)
            eventually(f"fault {name}: the traces show the cause", lambda q=evidence, s=since: search(q, s))
    finally:
        fault("DELETE")


def main():
    eventually("Grafana is up", lambda: get("/api/health"))
    for uid in ("prometheus", "loki", "tempo"):
        eventually(f"Grafana reaches {uid}", lambda uid=uid: get(f"/api/datasources/uid/{uid}/health")["status"] == "OK")
    if "No fault" not in request(f"{SHOP}/fault")[0]:
        sys.exit("FAIL  the shop is broken already: run make fix and wait a minute")
    request(f"{SHOP}/checkout", CART)
    check_signals()
    check_links()
    check_faults()
    # After the faults, because the panels with bad checkouts are empty in a healthy lab
    check_dashboards()
    eventually("after the fix the alert stops", lambda: not promql(FIRING), timeout=120)
    print("All good.")


if __name__ == "__main__":
    main()
