-- Xóa theo thứ tự ngược dependency.
--
-- Không DROP schema catalog/silver vì hai schema này thuộc quyền
-- sở hữu của migration 000003.

DROP TABLE IF EXISTS silver.observations;
DROP TABLE IF EXISTS silver.import_runs;

DROP TABLE IF EXISTS catalog.dataset_indicators;
DROP TABLE IF EXISTS catalog.indicators;
DROP TABLE IF EXISTS catalog.datasets;
DROP TABLE IF EXISTS catalog.sources;