-- +goose Up

-- Sensitive parameter defaults are secrets but were stored in plaintext in
-- tool_versions.params_json. Remove them from every historical version.
UPDATE tool_versions
SET params_json = (
  SELECT json_group_array(
    CASE
      WHEN json_extract(value, '$.sensitive') = 1
        THEN json_set(value, '$.default', '')
      ELSE value
    END
  )
  FROM json_each(tool_versions.params_json)
)
WHERE EXISTS (
  SELECT 1 FROM json_each(tool_versions.params_json)
  WHERE json_extract(value, '$.sensitive') = 1
    AND COALESCE(json_extract(value, '$.default'), '') <> ''
);

-- +goose Down

SELECT 1;
