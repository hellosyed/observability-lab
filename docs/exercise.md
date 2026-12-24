# Exercise: find out what broke

You are on call for a small web shop. Something breaks, and you find the cause with the telemetry alone. It takes about ten minutes.

Start the lab with `make up` and open <http://localhost:13000>. You land on the Shop dashboard. Give it a minute to fill up.

This is what a checkout does:

```
load ──> shop ──> stock      reserves all items of the cart in one call
             └──> payments   charges the card
```

Look at the healthy shop first: 5 checkouts a second, a p95 latency around 200 ms, and no errors.

## Break it

```bash
make break
```

This switches on one of three faults and doesn't say which. Don't look at the code or run `make fault` yet.

## Find it

**1. Is it bad?** Within about half a minute the alert fires. It covers failures and slowness together, because customers mind both: more than 5% of checkouts failed or took longer than 500 ms. *Checkouts by result* tells you which of the two it is.

**2. Where is it?** Compare the three panels by service. Which service has more requests, errors or latency than before? Keep in mind that the shop waits for the other two, so it always looks bad when they do.

**3. What does one bad checkout look like?** Open a trace in one of two ways:

- Hover over a diamond above the dashed line in *Checkout latency* and click **Open the trace**.
- Click a trace ID in *Bad checkouts: traces*. New traces take about ten seconds to show up here.

Look for the span that takes the time or has the error, open it and read its attributes.

**4. What did the services say?** Click **Related logs** in the trace. You get the log lines of all three services for this one checkout.

**5. Is it everyone?** One trace is an example, not a pattern. Open a few more, bad and good ones. Compare the attributes of the `POST /checkout` span: what do the bad ones have in common?

You are done when you can say which service it is, what is wrong with it, and which checkouts are hit.

## Check your answer

```bash
make fault   # the answer
make fix     # switches the fault off
```

The alert needs about a minute to stop, because it looks at the last minute. Run `make break` for another round, or pick one with `make break FAULT=slow-query`.

## The three faults

<details>
<summary>Spoilers</summary>

| | `expired-cert` | `slow-query` | `chatty-shop` |
| --- | --- | --- | --- |
| Checkouts | A third fail | A third are slow | Almost all are slow |
| By service | Errors in payments, and so in the shop | Latency in stock, and so in the shop | Latency in the shop only. Stock gets about twelve times the requests, each as fast as ever |
| Trace | `authorize card` failed, and `cart.card` is always `amex` | `UPDATE stock` takes most of the time, `db.rows_scanned` is 1,200,000, and `cart.products` always has a tent | A staircase of `POST /reserve` calls, one per item |
| Logs | `charge failed`, certificate has expired | `slow query` | `items reserved` again and again, with one item each |
| Cause | The certificate for one card network ran out | Carts with a tent miss the index | The shop reserves items one by one, and not in one call |

`chatty-shop` is the one to remember. No service is slow, nothing logs a warning, and the trace makes it plain at a glance.

</details>

## One more: break the telemetry

```bash
docker compose stop loki    # wait a minute
docker compose start loki
```

Watch *Waiting in the collector* on the Telemetry pipeline dashboard. The collector keeps the logs in memory while Loki is down and delivers them when it is back. What happens if the collector restarts in between?
