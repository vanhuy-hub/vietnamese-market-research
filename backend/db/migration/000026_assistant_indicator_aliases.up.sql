CREATE TABLE catalog.indicator_aliases (
    indicator_id bigint NOT NULL REFERENCES catalog.indicators(id) ON DELETE CASCADE,
    alias text NOT NULL CHECK (btrim(alias) <> ''),
    normalized_alias text NOT NULL CHECK (btrim(normalized_alias) <> ''),
    PRIMARY KEY (indicator_id, normalized_alias)
);

INSERT INTO catalog.indicator_aliases (indicator_id, alias, normalized_alias)
SELECT i.id, v.alias,
       btrim(regexp_replace(public.unaccent(lower(v.alias)), '[^a-z0-9]+', ' ', 'g'))
FROM catalog.indicators i
JOIN (VALUES
    ('population', 'dân số'), ('population', 'dân số trung bình'),
    ('population_density', 'mật độ dân số'), ('population_density', 'mật độ dân cư'),
    ('freight_volume', 'khối lượng hàng hóa vận chuyển'),
    ('freight_volume', 'hàng hóa vận tải'),
    ('freight_volume_per_capita', 'hàng hóa vận chuyển bình quân đầu người'),
    ('logistics_activity_score', 'điểm logistics'),
    ('logistics_activity_score', 'điểm hoạt động logistics'),
    ('trained_labor_rate', 'lao động qua đào tạo'),
    ('grdp_per_capita', 'GRDP bình quân đầu người'),
    ('grdp_growth_index', 'tăng trưởng GRDP'),
    ('industrial_production_index', 'chỉ số sản xuất công nghiệp'),
    ('annual_precipitation', 'lượng mưa'),
    ('annual_precipitation', 'tổng lượng mưa năm'),
    ('area', 'diện tích tự nhiên'), ('area', 'diện tích'),
    ('market_count', 'số chợ'), ('supermarket_count', 'số siêu thị'),
    ('shopping_center_count', 'số trung tâm thương mại')
) AS v(code, alias) ON i.code = v.code
ON CONFLICT DO NOTHING;
