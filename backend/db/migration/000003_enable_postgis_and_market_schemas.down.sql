DROP SCHEMA IF EXISTS silver;
DROP SCHEMA IF EXISTS catalog;
DROP SCHEMA IF EXISTS gis;

-- Không tự động DROP EXTENSION postgis vì extension có thể đang
-- được các schema hoặc ứng dụng khác trong database sử dụng.