-- Mở rộng hạ tầng chỉ tiêu dẫn xuất: ngoài điểm percentile còn hỗ trợ
-- tăng trưởng năm sau so với năm trước và tỷ lệ tử số/mẫu số.
ALTER TABLE catalog.market_score_definitions
    DROP CONSTRAINT market_score_definitions_method_check;

ALTER TABLE catalog.market_score_definitions
    ADD CONSTRAINT market_score_definitions_method_check
    CHECK (method IN ('weighted_percentile', 'year_over_year_growth', 'ratio'));

-- derived_metric dùng cho giá trị có đơn vị nghiệp vụ như % hoặc
-- triệu đồng/người; derived_score chỉ dành cho điểm xếp hạng 0-100.
ALTER TABLE gold.derived_indicator_values
    DROP CONSTRAINT derived_indicator_values_origin_check;

ALTER TABLE gold.derived_indicator_values
    ADD CONSTRAINT derived_indicator_values_origin_check
    CHECK (data_origin IN ('derived_score', 'derived_metric'));

COMMENT ON TABLE catalog.market_score_definitions IS
    'Định nghĩa có phiên bản cho score và các chỉ tiêu dẫn xuất có lineage.';

COMMENT ON COLUMN gold.derived_indicator_values.data_origin IS
    'derived_score cho điểm xếp hạng; derived_metric cho tăng trưởng, tỷ lệ và chỉ tiêu có đơn vị nghiệp vụ.';
