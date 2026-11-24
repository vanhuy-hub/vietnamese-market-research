CREATE SCHEMA gold;

COMMENT ON SCHEMA gold IS
    'Business-ready indicator facts transformed from Silver data.';


-- Cho phép Gold tạo foreign key kép, bảo đảm mapping_id và
-- indicator_id luôn thuộc cùng một dataset indicator mapping.
ALTER TABLE catalog.dataset_indicators
ADD CONSTRAINT dataset_indicators_id_indicator_unique
UNIQUE (id, indicator_id);


CREATE TABLE gold.indicator_values (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    -- Một Silver observation chỉ sinh một Gold fact.
    source_observation_id bigint NOT NULL UNIQUE
        REFERENCES silver.observations(id)
        ON DELETE RESTRICT,

    -- Quy tắc Catalog đã được sử dụng để transform.
    dataset_indicator_id bigint NOT NULL,

    -- Indicator được denormalize vào fact để API truy vấn nhanh.
    indicator_id bigint NOT NULL
        REFERENCES catalog.indicators(id)
        ON DELETE RESTRICT,

    CONSTRAINT indicator_values_mapping_indicator_fk
        FOREIGN KEY (dataset_indicator_id, indicator_id)
        REFERENCES catalog.dataset_indicators(id, indicator_id)
        ON DELETE RESTRICT,

    -- NULL cho tới khi geography được map đúng với boundary set.
    admin_area_id bigint
        REFERENCES gis.admin_areas(id)
        ON DELETE RESTRICT,

    period_code text,
    period_label text,
    period_year smallint,

    -- Giữ geography nguồn để không mất lineage khi admin_area_id
    -- chưa được giải quyết.
    source_geo_code text,
    source_geo_name text,

    geography_status text NOT NULL,

    -- Giá trị gốc từ Silver.
    source_value numeric,

    -- Đơn vị và hệ số của dữ liệu nguồn.
    source_unit text NOT NULL,
    scale_factor numeric NOT NULL,

    -- Giá trị chuẩn hóa phục vụ API.
    value numeric,

    -- Đơn vị chuẩn từ catalog.indicators.default_unit.
    unit text NOT NULL,

    -- Các dimension chưa được promote thành cột.
    extra_dimensions jsonb NOT NULL DEFAULT '{}'::jsonb,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT indicator_values_period_year_check
        CHECK (
            period_year IS NULL
            OR period_year BETWEEN 1800 AND 2200
        ),

    CONSTRAINT indicator_values_source_geo_code_not_blank_check
        CHECK (
            source_geo_code IS NULL
            OR char_length(btrim(source_geo_code)) > 0
        ),

    CONSTRAINT indicator_values_source_geo_name_not_blank_check
        CHECK (
            source_geo_name IS NULL
            OR char_length(btrim(source_geo_name)) > 0
        ),

    CONSTRAINT indicator_values_geography_status_check
        CHECK (
            geography_status IN (
                'resolved',
                'unresolved',
                'not_applicable'
            )
        ),

    -- resolved bắt buộc có admin_area_id.
    -- unresolved/not_applicable chưa được phép có admin_area_id.
    CONSTRAINT indicator_values_geography_resolution_check
        CHECK (
            (
                geography_status = 'resolved'
                AND admin_area_id IS NOT NULL
            )
            OR
            (
                geography_status IN (
                    'unresolved',
                    'not_applicable'
                )
                AND admin_area_id IS NULL
            )
        ),

    CONSTRAINT indicator_values_source_unit_not_blank_check
        CHECK (char_length(btrim(source_unit)) > 0),

    CONSTRAINT indicator_values_unit_not_blank_check
        CHECK (char_length(btrim(unit)) > 0),

    CONSTRAINT indicator_values_scale_factor_nonzero_check
        CHECK (scale_factor <> 0),

    -- Database tự bảo vệ công thức normalized value.
    CONSTRAINT indicator_values_normalized_value_check
        CHECK (
            value IS NOT DISTINCT FROM
            (source_value * scale_factor)
        ),

    CONSTRAINT indicator_values_extra_dimensions_object_check
        CHECK (jsonb_typeof(extra_dimensions) = 'object')
);


CREATE INDEX indicator_values_indicator_period_idx
    ON gold.indicator_values (
        indicator_id,
        period_year
    );

CREATE INDEX indicator_values_admin_indicator_period_idx
    ON gold.indicator_values (
        admin_area_id,
        indicator_id,
        period_year
    )
    WHERE admin_area_id IS NOT NULL;

CREATE INDEX indicator_values_source_geo_period_idx
    ON gold.indicator_values (
        source_geo_name,
        period_year
    )
    WHERE source_geo_name IS NOT NULL;

CREATE INDEX indicator_values_mapping_idx
    ON gold.indicator_values (dataset_indicator_id);

CREATE INDEX indicator_values_extra_dimensions_gin_idx
    ON gold.indicator_values
    USING gin (extra_dimensions);


COMMENT ON TABLE gold.indicator_values IS
    'Normalized indicator facts transformed from Silver observations.';

COMMENT ON COLUMN gold.indicator_values.source_observation_id IS
    'Lineage reference to the original cleaned Silver observation.';

COMMENT ON COLUMN gold.indicator_values.dataset_indicator_id IS
    'Catalog mapping rule used to interpret the Silver observation.';

COMMENT ON COLUMN gold.indicator_values.value IS
    'Normalized value equal to source_value multiplied by scale_factor.';

COMMENT ON COLUMN gold.indicator_values.extra_dimensions IS
    'Dimensions not promoted to indicator, geography or period columns.';