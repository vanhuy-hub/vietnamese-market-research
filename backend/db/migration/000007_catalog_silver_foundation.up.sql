-- ============================================================
-- CATALOG
-- ============================================================
--
-- Catalog lưu metadata và định nghĩa nghiệp vụ:
-- - dữ liệu đến từ đâu;
-- - bảng PXWeb nào;
-- - bảng đó cung cấp chỉ tiêu nào;
-- - điều kiện dimension nào ánh xạ thành một chỉ tiêu.
--
-- Catalog không chứa các giá trị thống kê theo tỉnh và năm.

CREATE TABLE catalog.sources (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    -- Ví dụ: nso_pxweb
    code text NOT NULL UNIQUE,

    -- Ví dụ: Tổng cục Thống kê PXWeb
    name text NOT NULL,

    -- Đơn vị công bố dữ liệu.
    publisher text NOT NULL,

    base_url text,

    -- Metadata mở rộng: giấy phép, ngôn ngữ, ghi chú...
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT sources_code_not_blank_check
        CHECK (char_length(btrim(code)) > 0),

    CONSTRAINT sources_name_not_blank_check
        CHECK (char_length(btrim(name)) > 0),

    CONSTRAINT sources_publisher_not_blank_check
        CHECK (char_length(btrim(publisher)) > 0),

    CONSTRAINT sources_metadata_object_check
        CHECK (jsonb_typeof(metadata) = 'object')
);


CREATE TABLE catalog.datasets (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    source_id bigint NOT NULL
        REFERENCES catalog.sources(id)
        ON DELETE RESTRICT,

    -- Tên database gốc, ví dụ: Dân số và lao động.
    source_database text NOT NULL,

    -- Mã bảng gốc, ví dụ: V02.01.px.
    source_table text NOT NULL,

    title text NOT NULL,

    -- Domain chuẩn hóa, ví dụ:
    -- population_labor, enterprise, industry.
    domain text NOT NULL,

    -- Danh sách dimension lấy từ manifest Silver.
    --
    -- Ví dụ:
    -- [
    --   "Địa phương",
    --   "Chỉ tiêu",
    --   "Năm"
    -- ]
    dimensions jsonb NOT NULL DEFAULT '[]'::jsonb,

    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,

    is_active boolean NOT NULL DEFAULT true,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT datasets_source_table_unique
        UNIQUE (source_id, source_database, source_table),

    CONSTRAINT datasets_source_database_not_blank_check
        CHECK (char_length(btrim(source_database)) > 0),

    CONSTRAINT datasets_source_table_not_blank_check
        CHECK (char_length(btrim(source_table)) > 0),

    CONSTRAINT datasets_title_not_blank_check
        CHECK (char_length(btrim(title)) > 0),

    CONSTRAINT datasets_domain_not_blank_check
        CHECK (char_length(btrim(domain)) > 0),

    CONSTRAINT datasets_dimensions_array_check
        CHECK (jsonb_typeof(dimensions) = 'array'),

    CONSTRAINT datasets_metadata_object_check
        CHECK (jsonb_typeof(metadata) = 'object')
);


CREATE TABLE catalog.indicators (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    -- Mã do hệ thống tự định nghĩa, ổn định và không phụ thuộc
    -- vào tên tiếng Việt trong PXWeb.
    --
    -- Ví dụ:
    -- population
    -- population_density
    -- active_enterprises
    code text NOT NULL UNIQUE,

    name text NOT NULL,

    domain text NOT NULL,

    description text,

    -- Đơn vị chuẩn dùng khi trả API.
    -- Đơn vị gốc vẫn được giữ trong dataset_indicators.
    default_unit text,

    -- NULL: chưa xác định.
    -- true: giá trị lớn thường được xem là tích cực.
    -- false: giá trị nhỏ thường được xem là tích cực.
    higher_is_better boolean,

    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,

    is_active boolean NOT NULL DEFAULT true,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT indicators_code_not_blank_check
        CHECK (char_length(btrim(code)) > 0),

    CONSTRAINT indicators_name_not_blank_check
        CHECK (char_length(btrim(name)) > 0),

    CONSTRAINT indicators_domain_not_blank_check
        CHECK (char_length(btrim(domain)) > 0),

    CONSTRAINT indicators_default_unit_not_blank_check
        CHECK (
            default_unit IS NULL
            OR char_length(btrim(default_unit)) > 0
        ),

    CONSTRAINT indicators_metadata_object_check
        CHECK (jsonb_typeof(metadata) = 'object')
);


CREATE TABLE catalog.dataset_indicators (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    dataset_id bigint NOT NULL
        REFERENCES catalog.datasets(id)
        ON DELETE CASCADE,

    indicator_id bigint NOT NULL
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,

    -- Điều kiện xác định dòng PXWeb thuộc chỉ tiêu nào.
    --
    -- Ví dụ với V02.01.px:
    -- {
    --   "Chỉ tiêu": "Mật độ dân số"
    -- }
    --
    -- Nếu toàn bộ dataset chỉ biểu diễn một chỉ tiêu thì selector
    -- có thể là object rỗng {}.
    selector jsonb NOT NULL DEFAULT '{}'::jsonb,

    -- Đơn vị đúng như dữ liệu nguồn.
    source_unit text,

    -- Hệ số chuyển đổi từ dữ liệu nguồn sang đơn vị chuẩn.
    -- Ví dụ nguồn là nghìn người nhưng đơn vị chuẩn là người:
    -- scale_factor = 1000.
    scale_factor numeric NOT NULL DEFAULT 1,

    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT dataset_indicators_dataset_indicator_unique
        UNIQUE (dataset_id, indicator_id),

    CONSTRAINT dataset_indicators_selector_object_check
        CHECK (jsonb_typeof(selector) = 'object'),

    CONSTRAINT dataset_indicators_source_unit_not_blank_check
        CHECK (
            source_unit IS NULL
            OR char_length(btrim(source_unit)) > 0
        )
);


-- ============================================================
-- SILVER
-- ============================================================
--
-- Silver lưu dữ liệu thống kê đã decode từ JSON-stat/CSV.
--
-- Dữ liệu PXWeb có các dimension khác nhau giữa từng bảng,
-- vì vậy:
-- - các trường thường xuyên truy vấn được đưa thành cột;
-- - các dimension thay đổi theo bảng được giữ trong JSONB.

CREATE TABLE silver.import_runs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    dataset_id bigint NOT NULL
        REFERENCES catalog.datasets(id)
        ON DELETE RESTRICT,

    -- Giá trị source_snapshot từ manifest Silver.
    -- Ví dụ: 20261115T002503+0700.
    source_snapshot text NOT NULL,

    source_manifest_path text NOT NULL,
    source_manifest_sha256 text NOT NULL,
    source_metadata_sha256 text,

    output_path text NOT NULL,
    output_sha256 text NOT NULL,

    expected_cells bigint,
    row_count bigint,

    include_nulls boolean NOT NULL DEFAULT true,

    status text NOT NULL DEFAULT 'pending',

    error_message text,

    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,

    started_at timestamptz,
    completed_at timestamptz,

    created_at timestamptz NOT NULL DEFAULT now(),

    -- Dùng cho foreign key kép từ observations, bảo đảm observation
    -- không tham chiếu nhầm dataset của một import run khác.
    CONSTRAINT import_runs_id_dataset_unique
        UNIQUE (id, dataset_id),

    -- Chống import lặp cùng một output.
    CONSTRAINT import_runs_snapshot_output_unique
        UNIQUE (dataset_id, source_snapshot, output_sha256),

    CONSTRAINT import_runs_source_snapshot_not_blank_check
        CHECK (char_length(btrim(source_snapshot)) > 0),

    CONSTRAINT import_runs_source_manifest_path_not_blank_check
        CHECK (char_length(btrim(source_manifest_path)) > 0),

    CONSTRAINT import_runs_output_path_not_blank_check
        CHECK (char_length(btrim(output_path)) > 0),

    CONSTRAINT import_runs_source_manifest_sha256_check
        CHECK (source_manifest_sha256 ~ '^[0-9a-f]{64}$'),

    CONSTRAINT import_runs_source_metadata_sha256_check
        CHECK (
            source_metadata_sha256 IS NULL
            OR source_metadata_sha256 ~ '^[0-9a-f]{64}$'
        ),

    CONSTRAINT import_runs_output_sha256_check
        CHECK (output_sha256 ~ '^[0-9a-f]{64}$'),

    CONSTRAINT import_runs_expected_cells_check
        CHECK (expected_cells IS NULL OR expected_cells >= 0),

    CONSTRAINT import_runs_row_count_check
        CHECK (row_count IS NULL OR row_count >= 0),

    CONSTRAINT import_runs_status_check
        CHECK (
            status IN (
                'pending',
                'running',
                'completed',
                'failed'
            )
        ),

    CONSTRAINT import_runs_completed_after_started_check
        CHECK (
            completed_at IS NULL
            OR started_at IS NULL
            OR completed_at >= started_at
        ),

    CONSTRAINT import_runs_metadata_object_check
        CHECK (jsonb_typeof(metadata) = 'object')
);


CREATE TABLE silver.observations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    import_run_id bigint NOT NULL,
    dataset_id bigint NOT NULL,

    -- Có thể NULL trong giai đoạn đầu nếu dữ liệu mới chỉ được
    -- decode nhưng chưa mapping vào indicator catalog.
    indicator_id bigint,

    -- Có thể NULL vì:
    -- - dữ liệu có thể là cấp quốc gia/vùng kinh tế;
    -- - dữ liệu 63 tỉnh chưa chắc map được với bộ địa giới 34 tỉnh;
    -- - tên địa phương nguồn có thể chưa được chuẩn hóa.
    admin_area_id bigint
        REFERENCES gis.admin_areas(id)
        ON DELETE SET NULL,

    -- Hai cột này lấy từ source_batch và __index của CSV Silver.
    source_batch integer NOT NULL,
    source_row_index bigint NOT NULL,

    period_code text,
    period_label text,
    period_year smallint,

    geo_code text,
    geo_name text,
    geo_level smallint,

    -- numeric giữ được cả số nguyên và số thập phân.
    -- value được phép NULL vì decoder đang chạy include_nulls=true.
    value numeric,

    -- Trạng thái từ JSON-stat, ví dụ missing/provisional nếu có.
    status text,

    -- Lưu các chiều biến động theo từng bảng PXWeb.
    --
    -- Ví dụ:
    -- {
    --   "Địa phương": {
    --     "code": "01",
    --     "label": "Hà Nội"
    --   },
    --   "Chỉ tiêu": {
    --     "code": "2",
    --     "label": "Mật độ dân số"
    --   },
    --   "Năm": {
    --     "code": "2024",
    --     "label": "2024"
    --   }
    -- }
    dimensions jsonb NOT NULL DEFAULT '{}'::jsonb,

    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT observations_import_run_dataset_fk
        FOREIGN KEY (import_run_id, dataset_id)
        REFERENCES silver.import_runs(id, dataset_id)
        ON DELETE CASCADE,

    -- Khi indicator_id có giá trị, indicator đó phải được khai báo
    -- là thuộc dataset tương ứng.
    CONSTRAINT observations_dataset_indicator_fk
        FOREIGN KEY (dataset_id, indicator_id)
        REFERENCES catalog.dataset_indicators(dataset_id, indicator_id)
        ON DELETE RESTRICT,

    -- Chống import trùng một dòng trong cùng snapshot/batch.
    CONSTRAINT observations_source_row_unique
        UNIQUE (import_run_id, source_batch, source_row_index),

    CONSTRAINT observations_source_batch_check
        CHECK (source_batch > 0),

    CONSTRAINT observations_source_row_index_check
        CHECK (source_row_index >= 0),

    CONSTRAINT observations_period_year_check
        CHECK (
            period_year IS NULL
            OR period_year BETWEEN 1800 AND 2200
        ),

    CONSTRAINT observations_geo_level_check
        CHECK (
            geo_level IS NULL
            OR geo_level BETWEEN 0 AND 3
        ),

    CONSTRAINT observations_dimensions_object_check
        CHECK (jsonb_typeof(dimensions) = 'object')
);


-- ============================================================
-- INDEXES
-- ============================================================

CREATE INDEX datasets_domain_idx
    ON catalog.datasets (domain)
    WHERE is_active = true;

CREATE INDEX indicators_domain_idx
    ON catalog.indicators (domain)
    WHERE is_active = true;

CREATE INDEX dataset_indicators_indicator_idx
    ON catalog.dataset_indicators (indicator_id);

CREATE INDEX import_runs_dataset_created_idx
    ON silver.import_runs (dataset_id, created_at DESC);

CREATE INDEX observations_dataset_period_idx
    ON silver.observations (dataset_id, period_year);

CREATE INDEX observations_indicator_period_idx
    ON silver.observations (indicator_id, period_year)
    WHERE indicator_id IS NOT NULL;

CREATE INDEX observations_admin_indicator_period_idx
    ON silver.observations (
        admin_area_id,
        indicator_id,
        period_year
    )
    WHERE admin_area_id IS NOT NULL;

CREATE INDEX observations_dimensions_gin_idx
    ON silver.observations
    USING gin (dimensions);