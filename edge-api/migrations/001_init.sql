CREATE TABLE IF NOT EXISTS assignments (
    id            BIGSERIAL PRIMARY KEY,
    entity_id     TEXT NOT NULL,
    flag_key      TEXT NOT NULL,
    variant_key   TEXT NOT NULL,
    assigned_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_assignments_flag_variant ON assignments (flag_key, variant_key);
CREATE INDEX IF NOT EXISTS idx_assignments_entity ON assignments (entity_id);

CREATE TABLE IF NOT EXISTS conversions (
    id            BIGSERIAL PRIMARY KEY,
    entity_id     TEXT NOT NULL,
    flag_key      TEXT NOT NULL,
    variant_key   TEXT NOT NULL,
    event_type    TEXT NOT NULL DEFAULT 'purchase',
    revenue_cents INTEGER NOT NULL DEFAULT 0,
    converted_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_conversions_flag_variant ON conversions (flag_key, variant_key);

-- Convenience view: conversion rate + revenue per variant
CREATE OR REPLACE VIEW variant_stats AS
SELECT
    a.flag_key,
    a.variant_key,
    COUNT(DISTINCT a.entity_id)                         AS assigned_count,
    COUNT(DISTINCT c.entity_id)                         AS converted_count,
    COALESCE(SUM(c.revenue_cents), 0)                   AS revenue_cents,
    ROUND(
        COUNT(DISTINCT c.entity_id)::numeric
        / NULLIF(COUNT(DISTINCT a.entity_id), 0) * 100, 2
    )                                                    AS conversion_rate_pct
FROM assignments a
LEFT JOIN conversions c
    ON c.entity_id = a.entity_id
   AND c.flag_key = a.flag_key
   AND c.variant_key = a.variant_key
GROUP BY a.flag_key, a.variant_key;
