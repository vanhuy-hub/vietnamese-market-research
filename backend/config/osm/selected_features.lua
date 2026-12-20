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
local local_transport_lines = osm2pgsql.define_table({
    name = 'local_transport_lines',
    schema = 'osm_stage',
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
    tertiary = true, tertiary_link = true,
}

local railways = {
    rail = true, light_rail = true, subway = true,
    tram = true, narrow_gauge = true,
}

local education_amenities = {
    kindergarten = true, school = true, college = true, university = true,
}

local waterways = {
    river = true, stream = true, canal = true,
}

local function mineral_subtype(tags, fallback)
    return tags.resource or tags.mineral or fallback
end

local function point_mineral_class(tags)
    if tags.man_made == 'mineshaft' or tags.man_made == 'adit' then
        return 'mineral_site', mineral_subtype(tags, tags.man_made)
    end
    if tags['disused:man_made'] == 'mineshaft' or
       tags['abandoned:man_made'] == 'mineshaft' then
        return 'mineral_site', mineral_subtype(tags, 'mineshaft')
    end
    if tags.historic == 'mine' or tags.historic == 'quarry' then
        return 'mineral_site', mineral_subtype(tags, tags.historic)
    end
    return nil, nil
end

local function point_class(tags)
    if tags.aeroway == 'aerodrome' or tags.aeroway == 'heliport' then
        return 'airport', tags.aeroway
    end
    if tags.harbour == 'yes' or tags.amenity == 'ferry_terminal' then
        return 'port', tags.amenity or tags.harbour
    end
    if tags.railway == 'station' or tags.railway == 'halt' then
        return 'railway', tags.railway
    end
    if tags.amenity == 'hospital' or tags.healthcare == 'hospital' then
        return 'hospital', tags.healthcare or tags.amenity
    end
    if education_amenities[tags.amenity] then
        return 'education', tags.amenity
    end
    if tags.natural == 'spring' or tags.natural == 'hot_spring' then
        return 'spring_waterfall', tags['spring:type'] or tags.natural
    end
    if tags.waterway == 'waterfall' then
        return 'spring_waterfall', 'waterfall'
    end
    if tags.natural == 'cave_entrance' then return 'cave', 'cave_entrance' end
    if tags.natural == 'peak' or tags.natural == 'volcano' then
        return 'peak', tags.natural
    end
    if tags.natural == 'beach' then return 'beach', 'beach' end
    local mineral_type, mineral_subtype_value = point_mineral_class(tags)
    if mineral_type then return mineral_type, mineral_subtype_value end
    return nil, nil
end

local function line_class(tags)
    if major_roads[tags.highway] then return 'major_road', tags.highway end
    if railways[tags.railway] then return 'railway', tags.railway end
    if waterways[tags.waterway] then return 'waterway', tags.waterway end
    return nil, nil
end

local local_roads = {
    residential = true,
    living_street = true,
    unclassified = true,
    track = true,
    road = true,
}

local paths = {
    pedestrian = true,
    footway = true,
    path = true,
    steps = true,
    cycleway = true,
    bridleway = true,
}

local function local_transport_class(tags)
    local highway = tags.highway
    -- Một quảng trường area=yes không phải là đường theo viền của nó.
    if not highway or tags.area == 'yes' then return nil, nil end

    if highway == 'service' then
        if tags.service == 'alley' then return 'alley', 'alley' end
        return 'service_road', tags.service or 'unspecified'
    end
    if local_roads[highway] then return 'local_road', highway end
    if paths[highway] then return 'path', highway end
    return nil, nil
end

local function area_class(tags)
    if tags.aeroway == 'aerodrome' or tags.aeroway == 'heliport' then
        return 'airport', tags.aeroway
    end
    if tags.harbour == 'yes' or tags.industrial == 'port' or
       tags.landuse == 'port' or tags.amenity == 'ferry_terminal' then
        return 'port', tags.industrial or tags.landuse or tags.amenity
    end
    if tags.railway == 'station' then return 'railway', tags.railway end
    if tags.amenity == 'hospital' or tags.healthcare == 'hospital' then
        return 'hospital', tags.healthcare or tags.amenity
    end
    if education_amenities[tags.amenity] then
        return 'education', tags.amenity
    end
    if tags.natural == 'water' or tags.waterway == 'riverbank' or
       tags.landuse == 'reservoir' then
        return 'water_body', tags.water or tags.landuse or tags.waterway
    end
    if tags.natural == 'wetland' then
        return 'wetland', tags.wetland or 'wetland'
    end
    if tags.natural == 'beach' then return 'beach', 'beach' end
    if tags.boundary == 'protected_area' or tags.boundary == 'national_park' or
       tags.leisure == 'nature_reserve' then
        return 'protected_area', tags.protection_title or tags.protect_class or
            tags.leisure or tags.boundary
    end
    if tags.landuse == 'quarry' or tags.industrial == 'mine' or
       tags['disused:landuse'] == 'quarry' or
       tags['abandoned:landuse'] == 'quarry' or
       tags.historic == 'quarry' then
        return 'mineral_site', mineral_subtype(
            tags, tags.industrial or tags.historic or 'quarry'
        )
    end
    if tags.landuse == 'industrial' then return 'industrial_area', tags.industrial end
    return nil, nil
end

local function row(object, feature_type, subtype, geometry)
    return {
        feature_type = feature_type,
        subtype = subtype,
        name = object.tags['name:vi'] or object.tags.name,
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

    local local_type, local_subtype = local_transport_class(object.tags)
    if local_type then
        local geometry = object:as_linestring()
        if not geometry:is_null() then
            local_transport_lines:insert(
                row(object, local_type, local_subtype, geometry)
            )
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
