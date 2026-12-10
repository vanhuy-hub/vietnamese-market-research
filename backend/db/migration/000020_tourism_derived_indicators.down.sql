-- Dữ liệu dẫn xuất có thể tái tạo; xóa các định nghĩa dùng schema mở rộng trước khi
-- khôi phục constraint cũ chỉ hỗ trợ weighted_percentile/derived_score.
DELETE FROM gold.derived_indicator_values AS derived
USING catalog.market_score_definitions AS definition,
      catalog.indicators AS indicator
WHERE derived.score_definition_id = definition.id
  AND definition.indicator_id = indicator.id
  AND indicator.code IN (
      'tourism_revenue_growth',
      'tourism_revenue_per_capita',
      'tourism_market_score',
      'freight_volume_per_capita',
      'logistics_activity_score'
  );

DELETE FROM catalog.market_score_definitions AS definition
USING catalog.indicators AS indicator
WHERE definition.indicator_id = indicator.id
  AND indicator.code IN (
      'tourism_revenue_growth',
      'tourism_revenue_per_capita',
      'tourism_market_score',
      'freight_volume_per_capita',
      'logistics_activity_score'
  );

ALTER TABLE gold.derived_indicator_values
    DROP CONSTRAINT derived_indicator_values_origin_check;

ALTER TABLE gold.derived_indicator_values
    ADD CONSTRAINT derived_indicator_values_origin_check
    CHECK (data_origin = 'derived_score');

ALTER TABLE catalog.market_score_definitions
    DROP CONSTRAINT market_score_definitions_method_check;

ALTER TABLE catalog.market_score_definitions
    ADD CONSTRAINT market_score_definitions_method_check
    CHECK (method = 'weighted_percentile');

COMMENT ON TABLE catalog.market_score_definitions IS
    'Định nghĩa có phiên bản cho các điểm hỗ trợ quyết định.';

COMMENT ON COLUMN gold.derived_indicator_values.data_origin IS NULL;
