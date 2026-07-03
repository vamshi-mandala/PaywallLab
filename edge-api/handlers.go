package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type server struct {
	db    *pgxpool.Pool
	redis *redis.Client
	flipt *fliptClient
}

const namespace = "default"

// GET /variant?flag=paywall_pricing&entity_id=abc123
// Serves a paywall variant to the client SDK snippet. Assignment is cached
// in Redis (sticky per entity) so a repeat visitor always sees the same
// variant for the life of the experiment, and is only written to Postgres
// once per entity/flag pair.
func (s *server) handleGetVariant(w http.ResponseWriter, r *http.Request) {
	flagKey := r.URL.Query().Get("flag")
	entityID := r.URL.Query().Get("entity_id")
	if flagKey == "" || entityID == "" {
		http.Error(w, "flag and entity_id are required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	cacheKey := "assign:" + flagKey + ":" + entityID
	if cached, err := s.redis.Get(ctx, cacheKey).Result(); err == nil && cached != "" {
		writeJSON(w, http.StatusOK, map[string]string{
			"flag_key":    flagKey,
			"variant_key": cached,
			"source":      "cache",
		})
		return
	}

	eval, err := s.flipt.EvaluateVariant(namespace, flagKey, entityID, map[string]string{})
	if err != nil {
		http.Error(w, "evaluation failed: "+err.Error(), http.StatusBadGateway)
		return
	}

	// Sticky-cache the assignment for 24h so re-evaluation isn't needed on
	// every page load.
	_ = s.redis.Set(ctx, cacheKey, eval.VariantKey, 24*time.Hour).Err()

	_, err = s.db.Exec(ctx, `
		INSERT INTO assignments (entity_id, flag_key, variant_key)
		VALUES ($1, $2, $3)`,
		entityID, flagKey, eval.VariantKey)
	if err != nil {
		// Don't fail the request over a logging write - the visitor still
		// needs their paywall variant.
		writeJSON(w, http.StatusOK, map[string]any{
			"flag_key":    flagKey,
			"variant_key": eval.VariantKey,
			"attachment":  eval.VariantAttach,
			"warning":     "assignment not logged: " + err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"flag_key":    flagKey,
		"variant_key": eval.VariantKey,
		"attachment":  eval.VariantAttach,
		"source":      "live",
	})
}

type convertRequest struct {
	EntityID     string `json:"entity_id"`
	FlagKey      string `json:"flag_key"`
	VariantKey   string `json:"variant_key"`
	EventType    string `json:"event_type"`
	RevenueCents int    `json:"revenue_cents"`
}

// POST /convert
// Records a conversion event fired by the client SDK (e.g. "purchase",
// "trial_started") against the variant the entity was assigned.
func (s *server) handlePostConvert(w http.ResponseWriter, r *http.Request) {
	var req convertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if req.EntityID == "" || req.FlagKey == "" || req.VariantKey == "" {
		http.Error(w, "entity_id, flag_key, and variant_key are required", http.StatusBadRequest)
		return
	}
	if req.EventType == "" {
		req.EventType = "purchase"
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	_, err := s.db.Exec(ctx, `
		INSERT INTO conversions (entity_id, flag_key, variant_key, event_type, revenue_cents)
		VALUES ($1, $2, $3, $4, $5)`,
		req.EntityID, req.FlagKey, req.VariantKey, req.EventType, req.RevenueCents)
	if err != nil {
		http.Error(w, "failed to record conversion: "+err.Error(), http.StatusInternalServerError)
		return
	}

	_ = s.redis.Incr(ctx, "conv_count:"+req.FlagKey+":"+req.VariantKey).Err()

	w.WriteHeader(http.StatusCreated)
}

// GET /stats?flag=paywall_pricing
// Powers the Next.js dashboard: assignment count, conversion count, and
// conversion rate per variant, pulled from the variant_stats view.
func (s *server) handleGetStats(w http.ResponseWriter, r *http.Request) {
	flagKey := r.URL.Query().Get("flag")
	if flagKey == "" {
		http.Error(w, "flag is required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	rows, err := s.db.Query(ctx, `
		SELECT variant_key, assigned_count, converted_count, revenue_cents, conversion_rate_pct
		FROM variant_stats
		WHERE flag_key = $1
		ORDER BY variant_key`,
		flagKey)
	if err != nil {
		http.Error(w, "query failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type variantStat struct {
		VariantKey        string  `json:"variant_key"`
		AssignedCount     int     `json:"assigned_count"`
		ConvertedCount    int     `json:"converted_count"`
		RevenueCents      int     `json:"revenue_cents"`
		ConversionRatePct float64 `json:"conversion_rate_pct"`
	}

	var results []variantStat
	for rows.Next() {
		var v variantStat
		if err := rows.Scan(&v.VariantKey, &v.AssignedCount, &v.ConvertedCount, &v.RevenueCents, &v.ConversionRatePct); err != nil {
			http.Error(w, "scan failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		results = append(results, v)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"flag_key": flagKey,
		"variants": results,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
