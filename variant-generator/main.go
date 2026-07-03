package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type generateRequest struct {
	FlagKey            string `json:"flag_key"`
	ProductDescription string `json:"product_description"`
	VariantCount       int    `json:"variant_count"`
}

func main() {
	oa := newOpenAIClient()
	flipt := newFliptAdminClient(getenv("FLIPT_ADDR", "http://localhost:8080"))

	mux := http.NewServeMux()

	// POST /generate
	// Body: {"flag_key": "paywall_pricing", "product_description": "...", "variant_count": 3}
	// Generates N paywall copy variants with OpenAI, creates the flag in
	// Flipt if it doesn't exist, and registers each variant so the edge-api
	// can start serving/splitting traffic against them immediately.
	mux.HandleFunc("POST /generate", func(w http.ResponseWriter, r *http.Request) {
		var req generateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if req.FlagKey == "" || req.ProductDescription == "" {
			http.Error(w, "flag_key and product_description are required", http.StatusBadRequest)
			return
		}
		if req.VariantCount <= 0 {
			req.VariantCount = 3
		}

		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()

		variants, err := oa.GenerateVariants(ctx, req.ProductDescription, req.VariantCount)
		if err != nil {
			http.Error(w, "generation failed: "+err.Error(), http.StatusBadGateway)
			return
		}

		if err := flipt.EnsureFlag(ctx, req.FlagKey, req.FlagKey); err != nil {
			http.Error(w, "flag creation failed: "+err.Error(), http.StatusBadGateway)
			return
		}

		for _, v := range variants {
			if err := flipt.CreateVariant(ctx, req.FlagKey, v); err != nil {
				log.Printf("warning: failed to create variant %s: %v", v.Key, err)
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"flag_key": req.FlagKey,
			"variants": variants,
		})
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	port := getenv("PORT", "8091")
	log.Printf("variant-generator listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
