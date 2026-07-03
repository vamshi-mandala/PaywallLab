# PaywallLab

Open-source A/B testing engine that auto-generates paywall/pricing-page variants with the OpenAI API and serves them via a Go edge API. A Next.js dashboard tracks conversion lift per variant in real time.

A developer drops one JS snippet into their app. PaywallLab assigns each visitor to a paywall variant, serves it, and records whether they convert — all without a redeploy.

## Architecture

```
┌────────────┐      ┌──────────────────┐      ┌───────────┐
│  Client SDK │ ---> │     edge-api      │ ---> │   Flipt    │  (variant evaluation
│  (JS snippet)│      │  (Go, hot path)   │      │  (flag/    │   & traffic splitting)
└────────────┘      └────────┬─────────┘      │  variant   │
                              │                 │  storage)  │
                     ┌────────┴─────────┐      └───────────┘
                     │ Postgres + Redis  │
                     │ assignments,      │
                     │ conversions,      │
                     │ sticky-cache      │
                     └────────┬─────────┘
                              │
                     ┌────────┴─────────┐
                     │   dashboard       │
                     │  (Next.js/Tailwind)│
                     └───────────────────┘

┌─────────────────────┐      ┌───────────┐
│  variant-generator    │ ---> │   OpenAI   │  generates N distinct paywall
│  (Go, admin-side)      │      │    API     │  copy variants, pushes them
└──────────┬────────────┘      └───────────┘  into Flipt as flag variants
           │
           └──────────────────> Flipt (admin API)
```

**Why Flipt underneath:** rather than reimplement flag storage, traffic-splitting, and sticky assignment from scratch, PaywallLab runs [Flipt](https://github.com/flipt-io/flipt) as its evaluation engine and builds the actually-novel parts on top of it: AI-generated variant content, conversion tracking, and the analytics dashboard.

- **edge-api** (Go) — the hot path. Evaluates a variant for a visitor via Flipt, sticky-caches the assignment in Redis, logs it to Postgres, and exposes a `/convert` webhook. This is the service load-tested with k6.
- **variant-generator** (Go) — the admin path. Calls the OpenAI API to write N paywall copy variants with distinct conversion angles (urgency, value-framing, social proof, etc.), then registers them as Flipt flag variants.
- **dashboard** (Next.js + Tailwind) — polls `edge-api /stats` and shows conversion rate + revenue per variant, highlighting the current leader.
- **Flipt** — unmodified, run via Docker, handles flag/variant storage and evaluation.

## Quickstart

```bash
cp .env.example .env   # add your OPENAI_API_KEY
docker compose up --build
```

- Flipt UI: http://localhost:8080
- edge-api: http://localhost:8090
- variant-generator: http://localhost:8091
- dashboard: http://localhost:3000

### 1. Generate variants for a new experiment

```bash
curl -X POST http://localhost:8091/generate \
  -H "Content-Type: application/json" \
  -d '{
    "flag_key": "paywall_pricing",
    "product_description": "A habit-tracking app, $9.99/mo or $79/yr",
    "variant_count": 3
  }'
```

### 2. Serve a variant to a visitor (what the client SDK snippet calls)

```bash
curl "http://localhost:8090/variant?flag=paywall_pricing&entity_id=user_123"
```

### 3. Record a conversion

```bash
curl -X POST http://localhost:8090/convert \
  -H "Content-Type: application/json" \
  -d '{"entity_id":"user_123","flag_key":"paywall_pricing","variant_key":"variant_a","event_type":"purchase","revenue_cents":999}'
```

### 4. Watch conversion lift on the dashboard

Open http://localhost:3000 — it polls `/stats` every 15s.

## Load testing

```bash
k6 run --env BASE_URL=http://localhost:8090 loadtest/variant_endpoint.js
```

Ramps to a sustained 5,000 req/s against the `/variant` endpoint using k6's constant-arrival-rate executor, with p95 < 100ms and p99 < 250ms thresholds. Results become your "load-tested to 5K req/s" claim — rerun it and paste your own numbers into the README once you've verified them on your machine, don't just take the target thresholds as an accomplished benchmark.

## Client SDK snippet (concept)

```html
<script>
  fetch("https://your-paywalllab-host/variant?flag=paywall_pricing&entity_id=" + userId)
    .then((r) => r.json())
    .then((v) => renderPaywall(v.attachment));
</script>
```

## Status / honesty notes

- Flipt's REST evaluation API paths in `edge-api/flipt.go` and `variant-generator/flipt_admin.go` are written against Flipt's documented shape but **should be verified against the exact Flipt version you deploy** before you demo this — Flipt's API surface has shifted across releases (v1 REST vs OFREP).
- This code hasn't been compiled in this environment (no Go toolchain available here) — run `go build ./...` in each service locally before you push, and fix anything that doesn't match your Flipt version's actual API.
- No auth on any endpoint yet. Fine for a portfolio demo, not for anything real — add an API key check on `edge-api` before you put a real domain behind it.

## Resume line

> PaywallLab — Open-source A/B testing engine that auto-generates paywall variants with the OpenAI API and serves them via a Golang edge API (load-tested to 5K req/s); Next.js analytics dashboard tracks conversion lift per variant. github.com/YOUR_USERNAME/PaywallLab | live demo
