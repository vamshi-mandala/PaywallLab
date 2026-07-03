"use client";

import { useEffect, useState } from "react";

type VariantStat = {
  variant_key: string;
  assigned_count: number;
  converted_count: number;
  revenue_cents: number;
  conversion_rate_pct: number;
};

const EDGE_API_URL = process.env.NEXT_PUBLIC_EDGE_API_URL || "http://localhost:8090";

export default function Dashboard() {
  const [flagKey, setFlagKey] = useState("paywall_pricing");
  const [stats, setStats] = useState<VariantStat[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function loadStats() {
    setLoading(true);
    setError(null);
    try {
      const res = await fetch(`${EDGE_API_URL}/stats?flag=${encodeURIComponent(flagKey)}`);
      if (!res.ok) throw new Error(`edge-api returned ${res.status}`);
      const data = await res.json();
      setStats(data.variants ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "failed to load stats");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    loadStats();
    const id = setInterval(loadStats, 15000);
    return () => clearInterval(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [flagKey]);

  const maxRate = Math.max(1, ...stats.map((s) => s.conversion_rate_pct || 0));
  const leader = [...stats].sort((a, b) => b.conversion_rate_pct - a.conversion_rate_pct)[0];

  return (
    <main className="max-w-3xl mx-auto px-6 py-12">
      <h1 className="text-2xl font-semibold tracking-tight">PaywallLab</h1>
      <p className="text-slate-400 mt-1 text-sm">
        Conversion lift per auto-generated paywall variant.
      </p>

      <div className="mt-6 flex gap-2">
        <input
          className="bg-slate-900 border border-slate-800 rounded px-3 py-2 text-sm flex-1"
          value={flagKey}
          onChange={(e) => setFlagKey(e.target.value)}
          placeholder="flag key, e.g. paywall_pricing"
        />
        <button
          onClick={loadStats}
          className="bg-indigo-600 hover:bg-indigo-500 transition-colors rounded px-4 py-2 text-sm font-medium"
        >
          Refresh
        </button>
      </div>

      {error && <p className="mt-4 text-sm text-red-400">{error}</p>}
      {loading && stats.length === 0 && <p className="mt-6 text-sm text-slate-500">Loading…</p>}

      <div className="mt-8 space-y-4">
        {stats.map((v) => (
          <div key={v.variant_key} className="border border-slate-800 rounded-lg p-4">
            <div className="flex justify-between items-baseline">
              <span className="font-medium">
                {v.variant_key}
                {leader && v.variant_key === leader.variant_key && stats.length > 1 && (
                  <span className="ml-2 text-xs text-emerald-400 border border-emerald-900 rounded px-1.5 py-0.5">
                    leading
                  </span>
                )}
              </span>
              <span className="text-sm text-slate-400">
                {v.conversion_rate_pct ?? 0}% · {v.converted_count}/{v.assigned_count}
              </span>
            </div>
            <div className="mt-2 h-2 bg-slate-900 rounded overflow-hidden">
              <div
                className="h-full bg-indigo-500"
                style={{ width: `${((v.conversion_rate_pct || 0) / maxRate) * 100}%` }}
              />
            </div>
            <div className="mt-1 text-xs text-slate-500">
              ${(v.revenue_cents / 100).toFixed(2)} revenue tracked
            </div>
          </div>
        ))}

        {!loading && stats.length === 0 && !error && (
          <p className="text-sm text-slate-500">
            No assignments yet for this flag. Hit the edge-api /variant endpoint to generate traffic.
          </p>
        )}
      </div>
    </main>
  );
}
