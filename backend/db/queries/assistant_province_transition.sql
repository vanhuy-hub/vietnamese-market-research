-- name: ListAssistantProvinceCrosswalk :many
SELECT source.code AS source_code, source.name AS source_name,
       coalesce(nullif(source.source_properties->>'fullName',''), source.name)::text AS source_full_name,
       target.code AS target_code, target.name AS target_name,
       coalesce(nullif(target.source_properties->>'fullName',''), target.name)::text AS target_full_name,
       to_char(c.effective_from, 'YYYY-MM-DD')::text AS conversion_date
FROM gis.admin_area_crosswalk_sets c
JOIN gis.boundary_sets old_set ON old_set.id = c.source_boundary_set_id AND old_set.code = 'vn_admin_pre_2025_63'
JOIN gis.boundary_sets new_set ON new_set.id = c.target_boundary_set_id AND new_set.code = 'vn_admin_2025_34'
JOIN gis.admin_area_crosswalk_entries e ON e.crosswalk_set_id = c.id
JOIN gis.admin_areas source ON source.id = e.source_admin_area_id AND source.boundary_set_id = old_set.id AND source.admin_level = 1
JOIN gis.admin_areas target ON target.id = e.target_admin_area_id AND target.boundary_set_id = new_set.id AND target.admin_level = 1
WHERE c.code = 'vn_admin_pre_2025_63_to_2025_34'
ORDER BY target.name, target.code, source.name, source.code;
