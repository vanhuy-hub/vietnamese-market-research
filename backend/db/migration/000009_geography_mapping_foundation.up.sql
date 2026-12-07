-- ============================================================
-- DATASET GEOGRAPHY VERSION
-- ============================================================

-- Xác định phiên bản địa giới mà dữ liệu của dataset đang sử dụng.
--
-- Ví dụ:
-- V02.01.px hiện sử dụng danh sách tỉnh trước sắp xếp 2025,
-- vì vậy geography_boundary_set_id sẽ trỏ tới:
-- vn_admin_pre_2025_63.
--
-- Cột cho phép NULL vì không phải dataset nào cũng có dimension
-- địa phương.
ALTER TABLE catalog.datasets
ADD COLUMN geography_boundary_set_id bigint;

ALTER TABLE catalog.datasets
ADD CONSTRAINT datasets_geography_boundary_set_fk
FOREIGN KEY (geography_boundary_set_id)
REFERENCES gis.boundary_sets(id)
ON DELETE RESTRICT;

-- Composite unique này phục vụ foreign key từ
-- catalog.geography_mappings.
--
-- Nó bảo đảm dataset_id thực sự thuộc source_id được ghi trong
-- geography mapping.
ALTER TABLE catalog.datasets
ADD CONSTRAINT datasets_id_source_unique
UNIQUE (id, source_id);

CREATE INDEX datasets_geography_boundary_set_idx
    ON catalog.datasets (geography_boundary_set_id)
    WHERE geography_boundary_set_id IS NOT NULL;

COMMENT ON COLUMN catalog.datasets.geography_boundary_set_id IS
    'Administrative boundary version used by the source geography dimension. NULL means the dataset has no geography or has not been classified yet.';


-- ============================================================
-- GEOGRAPHY NAME NORMALIZATION
-- ============================================================

-- Chuẩn hóa tên để so sánh ổn định:
-- - bỏ khoảng trắng đầu/cuối;
-- - chuyển về chữ thường;
-- - bỏ dấu tiếng Việt;
-- - gom nhiều khoảng trắng liên tiếp thành một khoảng trắng.
--
-- Cố ý không xóa dấu chấm, dấu gạch ngang hoặc tiền tố "TP.".
-- Những trường hợp đó phải được khai báo alias rõ ràng để tránh
-- fuzzy matching nhầm địa phương.
CREATE FUNCTION catalog.normalize_geo_name(input_name text)
RETURNS text
LANGUAGE sql
IMMUTABLE
STRICT
PARALLEL SAFE
AS $function$
    SELECT regexp_replace(
        lower(public.unaccent(btrim(input_name))),
        '[[:space:]]+',
        ' ',
        'g'
    );
$function$;

COMMENT ON FUNCTION catalog.normalize_geo_name(text) IS
    'Normalizes source geography names for deterministic matching without fuzzy matching.';


-- ============================================================
-- GEOGRAPHY MAPPINGS
-- ============================================================

CREATE TABLE catalog.geography_mappings (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    -- Nguồn dữ liệu chứa tên địa phương.
    -- Ví dụ: nso_pxweb.
    source_id bigint NOT NULL
        REFERENCES catalog.sources(id)
        ON DELETE RESTRICT,

    -- NULL:
    -- mapping dùng chung cho tất cả dataset của source.
    --
    -- NOT NULL:
    -- mapping override chỉ áp dụng cho một dataset cụ thể.
    dataset_id bigint,

    -- Phiên bản địa giới đích.
    boundary_set_id bigint NOT NULL
        REFERENCES gis.boundary_sets(id)
        ON DELETE RESTRICT,

    -- Tên nguyên bản xuất hiện trong PXWeb.
    source_geo_name text NOT NULL,

    -- PostgreSQL tự sinh bằng normalize_geo_name().
    -- Application không được tự truyền cột này khi INSERT.
    normalized_geo_name text
        GENERATED ALWAYS AS (
            catalog.normalize_geo_name(source_geo_name)
        ) STORED,

    -- NULL khi:
    -- - địa lý là vùng/CẢ NƯỚC, không phải đơn vị hành chính;
    -- - chưa tìm được admin area;
    -- - đơn vị lịch sử không tồn tại trong boundary set.
    admin_area_id bigint,

    -- resolved:
    --   đã ánh xạ tới gis.admin_areas.
    --
    -- not_applicable:
    --   CẢ NƯỚC, vùng kinh tế hoặc giá trị không phải đơn vị
    --   hành chính.
    --
    -- unresolved:
    --   có vẻ là địa lý nhưng chưa thể ánh xạ an toàn.
    resolution_status text NOT NULL,

    -- exact:
    --   tên nguồn và tên GIS giống nhau.
    --
    -- normalized:
    --   giống nhau sau khi lower/unaccent.
    --
    -- alias:
    --   tên nguồn là một biến thể được khai báo rõ ràng.
    --
    -- manual:
    --   quyết định thủ công hoặc phân loại đặc biệt.
    match_method text NOT NULL,

    notes text,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    -- Nếu dataset_id có giá trị, dataset phải thuộc source_id
    -- tương ứng. Không thể gắn dataset của source A vào mapping
    -- của source B.
    CONSTRAINT geography_mappings_dataset_source_fk
        FOREIGN KEY (dataset_id, source_id)
        REFERENCES catalog.datasets(id, source_id)
        ON DELETE CASCADE,

    -- Bảo đảm admin_area_id thuộc đúng boundary_set_id.
    --
    -- Ví dụ: không thể map dataset 63 tỉnh vào admin_area của
    -- boundary set 34 tỉnh do nhầm ID.
    CONSTRAINT geography_mappings_area_boundary_fk
        FOREIGN KEY (admin_area_id, boundary_set_id)
        REFERENCES gis.admin_areas(id, boundary_set_id)
        ON DELETE RESTRICT,

    CONSTRAINT geography_mappings_source_name_not_blank_check
        CHECK (char_length(btrim(source_geo_name)) > 0),

    CONSTRAINT geography_mappings_normalized_name_not_blank_check
        CHECK (char_length(btrim(normalized_geo_name)) > 0),

    CONSTRAINT geography_mappings_resolution_status_check
        CHECK (
            resolution_status IN (
                'resolved',
                'unresolved',
                'not_applicable'
            )
        ),

    CONSTRAINT geography_mappings_match_method_check
        CHECK (
            match_method IN (
                'exact',
                'normalized',
                'alias',
                'manual'
            )
        ),

    -- resolved bắt buộc phải có admin_area_id.
    -- Hai trạng thái còn lại không được gắn admin_area_id.
    CONSTRAINT geography_mappings_resolution_check
        CHECK (
            (
                resolution_status = 'resolved'
                AND admin_area_id IS NOT NULL
            )
            OR
            (
                resolution_status IN (
                    'unresolved',
                    'not_applicable'
                )
                AND admin_area_id IS NULL
            )
        ),

    CONSTRAINT geography_mappings_notes_not_blank_check
        CHECK (
            notes IS NULL
            OR char_length(btrim(notes)) > 0
        )
);


-- Một tên chuẩn hóa chỉ có một mapping chung trong cùng
-- source + boundary set.
CREATE UNIQUE INDEX geography_mappings_global_unique_idx
    ON catalog.geography_mappings (
        source_id,
        boundary_set_id,
        normalized_geo_name
    )
    WHERE dataset_id IS NULL;


-- Một tên chuẩn hóa chỉ có một override trong cùng dataset.
CREATE UNIQUE INDEX geography_mappings_dataset_unique_idx
    ON catalog.geography_mappings (
        dataset_id,
        boundary_set_id,
        normalized_geo_name
    )
    WHERE dataset_id IS NOT NULL;


-- Phục vụ truy vấn ngược:
-- admin area này đang được những tên nguồn nào ánh xạ tới.
CREATE INDEX geography_mappings_admin_area_idx
    ON catalog.geography_mappings (
        admin_area_id,
        source_id
    )
    WHERE admin_area_id IS NOT NULL;


-- Phục vụ báo cáo các mapping chưa giải quyết hoặc không áp dụng.
CREATE INDEX geography_mappings_non_resolved_idx
    ON catalog.geography_mappings (
        source_id,
        boundary_set_id,
        resolution_status
    )
    WHERE resolution_status <> 'resolved';


COMMENT ON TABLE catalog.geography_mappings IS
    'Auditable mappings from source geography labels to versioned GIS administrative areas.';

COMMENT ON COLUMN catalog.geography_mappings.dataset_id IS
    'NULL for source-wide mapping; non-NULL for a dataset-specific override.';

COMMENT ON COLUMN catalog.geography_mappings.source_geo_name IS
    'Original geography label from the source dataset.';

COMMENT ON COLUMN catalog.geography_mappings.normalized_geo_name IS
    'Generated deterministic normalized source geography name.';

COMMENT ON COLUMN catalog.geography_mappings.admin_area_id IS
    'Resolved administrative area; NULL for unresolved or non-administrative geography.';

COMMENT ON COLUMN catalog.geography_mappings.resolution_status IS
    'Resolution state: resolved, unresolved, or not_applicable.';

COMMENT ON COLUMN catalog.geography_mappings.match_method IS
    'How the mapping was established: exact, normalized, alias, or manual.';