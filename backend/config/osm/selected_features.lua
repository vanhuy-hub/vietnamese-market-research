-- Mục đích:
--   Lọc PBF Việt Nam thành bốn bảng staging nhỏ cho các layer bản đồ cần thiết.
-- Input: node/way/relation do osm2pgsql Flex đọc từ .osm.pbf.
-- Output: point, line, polygon-way và polygon-relation trong osm_stage, EPSG:4326.
-- Lưu ý: staging có thể bị tạo lại; dữ liệu phục vụ API nằm ở gis.osm_features.

local common_columns = {
    { column = 'feature_type', type = 'text', not_null = true },
    { column = 'subtype', type = 'text' },
    { column = 'name', type = 'text' },
    { column = 'tags', type = 'jsonb' },
}

local function columns_with_geometry(geometry_type)
    local columns = {}
    for _, column in ipairs(common_columns) do
        table.insert(columns, column)
    end
    table.insert(columns, {
        column = 'geom', type = geometry_type, projection = 4326, not_null = true
    })
    return columns
end

local points = osm2pgsql.define_table({
    name = 'selected_points', schema = 'osm_stage',
    ids = { type = 'node', id_column = 'osm_id' },
    columns = columns_with_geometry('point'),
})

local lines = osm2pgsql.define_table({
    name = 'selected_lines', schema = 'osm_stage',
    ids = { type = 'way', id_column = 'osm_id' },
    columns = columns_with_geometry('linestring'),
})

local polygon_ways = osm2pgsql.define_table({
    name = 'selected_polygon_ways', schema = 'osm_stage',
    ids = { type = 'way', id_column = 'osm_id' },
    columns = columns_with_geometry('polygon'),
})

local polygon_relations = osm2pgsql.define_table({
    name = 'selected_polygon_relations', schema = 'osm_stage',
    ids = { type = 'relation', id_column = 'osm_id' },
    columns = columns_with_geometry('multipolygon'),
})

local major_roads = {
    motorway = true, motorway_link = true,
    trunk = true, trunk_link = true,
    primary = true, primary_link = true,
    secondary = true, secondary_link = true,
}

local function point_class(tags)
    if tags.aeroway == 'aerodrome' then return 'airport', tags.aerodrome end
    if tags.harbour == 'yes' or tags.amenity == 'ferry_terminal' then
        return 'port', tags.amenity or tags.harbour
    end
    if tags.railway == 'station' or tags.railway == 'halt' then
        return 'railway_station', tags.railway
    end
    if tags.amenity == 'hospital' then return 'hospital', tags.healthcare end
    if tags.amenity == 'university' then return 'university', tags.operator_type end
    return nil, nil
end

local function line_class(tags)
    if major_roads[tags.highway] then return 'major_road', tags.highway end
    if tags.railway == 'rail' then return 'railway', tags.railway end
    return nil, nil
end

local function area_class(tags)
    if tags.aeroway == 'aerodrome' then return 'airport', tags.aerodrome end
    if tags.harbour == 'yes' or tags.industrial == 'port' or
       tags.landuse == 'port' or tags.amenity == 'ferry_terminal' then
        return 'port', tags.industrial or tags.landuse or tags.amenity
    end
    if tags.railway == 'station' then return 'railway_station', tags.railway end
    if tags.amenity == 'hospital' then return 'hospital', tags.healthcare end
    if tags.amenity == 'university' then return 'university', tags.operator_type end
    if tags.landuse == 'industrial' then return 'industrial_area', tags.industrial end
    return nil, nil
end

local function row(object, feature_type, subtype, geometry)
    return {
        feature_type = feature_type,
        subtype = subtype,
        name = object.tags.name or object.tags['name:vi'],
        tags = object.tags,
        geom = geometry,
    }
end

function osm2pgsql.process_node(object)
    local feature_type, subtype = point_class(object.tags)
    if feature_type then
        local geometry = object:as_point()
        if not geometry:is_null() then
            points:insert(row(object, feature_type, subtype, geometry))
        end
    end
end

function osm2pgsql.process_way(object)
    local feature_type, subtype = line_class(object.tags)
    if feature_type then
        local geometry = object:as_linestring()
        if not geometry:is_null() then
            lines:insert(row(object, feature_type, subtype, geometry))
        end
    end

    local area_type, area_subtype = area_class(object.tags)
    if area_type and object.is_closed then
        local geometry = object:as_polygon()
        if not geometry:is_null() then
            polygon_ways:insert(row(object, area_type, area_subtype, geometry))
        end
    end
end

function osm2pgsql.process_relation(object)
    if object.tags.type ~= 'multipolygon' then return end
    local feature_type, subtype = area_class(object.tags)
    if feature_type then
        local geometry = object:as_multipolygon()
        if not geometry:is_null() then
            polygon_relations:insert(row(object, feature_type, subtype, geometry))
        end
    end
end
