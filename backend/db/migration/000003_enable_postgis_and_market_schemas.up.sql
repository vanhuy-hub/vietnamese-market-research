CREATE EXTENSION IF NOT EXISTS postgis;

CREATE SCHEMA gis; 

CREATE SCHEMA catalog;
CREATE SCHEMA silver;

COMMENT ON SCHEMA gis IS
    'Administrative boundaries, points of interest and spatial data.';

COMMENT ON SCHEMA catalog IS
    'Indicator definitions and source metadata.';

COMMENT ON SCHEMA silver IS
    'Cleaned and standardized statistical observations.';