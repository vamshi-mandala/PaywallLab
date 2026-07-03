import http from "k6/http";
import { check, sleep } from "k6";

// Load-tests the edge-api's variant assignment endpoint, the hot path a
// real client SDK hits on every paywall impression.
//
// Run:
//   k6 run --env BASE_URL=http://localhost:8090 loadtest/variant_endpoint.js
//
// Ramps to a target RPS using the constant-arrival-rate executor so the
// result is an actual req/s number, not just "N virtual users" (which
// doesn't map cleanly to req/s once response times vary).

export const options = {
  scenarios: {
    variant_load: {
      executor: "ramping-arrival-rate",
      startRate: 100,
      timeUnit: "1s",
      preAllocatedVUs: 200,
      maxVUs: 1000,
      stages: [
        { target: 1000, duration: "30s" },
        { target: 5000, duration: "1m" },
        { target: 5000, duration: "2m" }, // hold at 5k req/s
        { target: 0, duration: "30s" },
      ],
    },
  },
  thresholds: {
    http_req_duration: ["p(95)<100", "p(99)<250"],
    http_req_failed: ["rate<0.01"],
  },
};

const BASE_URL = __ENV.BASE_URL || "http://localhost:8090";

export default function () {
  const entityId = `user_${Math.floor(Math.random() * 1_000_000)}`;
  const res = http.get(`${BASE_URL}/variant?flag=paywall_pricing&entity_id=${entityId}`);

  check(res, {
    "status is 200": (r) => r.status === 200,
    "has variant_key": (r) => {
      try {
        return JSON.parse(r.body).variant_key !== undefined;
      } catch {
        return false;
      }
    },
  });

  sleep(0.01);
}
