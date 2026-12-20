-- name: SaveOwnedAdvisoryRun :execrows
INSERT INTO chat.advisory_runs (
    id, conversation_id, assistant_message_id, question, brief_json, profile_code, profile_version,
    boundary_code, data_year, legal_as_of, evidence_json, scores_json
)
SELECT sqlc.arg(run_id)::uuid, c.id, m.id, u.content, sqlc.arg(brief_json)::jsonb,
       sqlc.arg(profile_code)::text, sqlc.arg(profile_version)::text, sqlc.arg(boundary_code)::text,
       nullif(sqlc.arg(data_year)::smallint, 0),
       nullif(sqlc.arg(legal_as_of)::text, '')::date,
       sqlc.arg(evidence_json)::jsonb, sqlc.arg(scores_json)::jsonb
FROM chat.conversations c
JOIN chat.messages m ON m.conversation_id=c.id AND m.role='assistant'
JOIN chat.messages u ON u.id=m.reply_to_message_id AND u.conversation_id=c.id AND u.role='user'
WHERE c.id=sqlc.arg(conversation_id)::uuid AND c.user_id=sqlc.arg(user_id)::uuid
  AND m.id=sqlc.arg(message_id)::bigint;

-- name: SaveAdvisoryCandidateResults :exec
INSERT INTO chat.advisory_candidate_results (run_id, ordinal, candidate_name, assessment_json)
SELECT sqlc.arg(run_id)::uuid, item.ordinality::integer, item.candidate ->> 'name',
       coalesce(item.candidate -> 'assessment', '{}'::jsonb)
FROM jsonb_array_elements(sqlc.arg(candidates)::jsonb) WITH ORDINALITY AS item(candidate, ordinality);

-- name: GetOwnedAdvisoryRun :one
SELECT r.id, r.question, r.brief_json, r.profile_code, r.profile_version, r.boundary_code, r.data_year,
       r.legal_as_of, r.evidence_json, r.scores_json, r.created_at
FROM chat.advisory_runs r
JOIN chat.conversations c ON c.id=r.conversation_id
JOIN public.users u ON u.id=c.user_id AND u.status='active'
WHERE r.id=sqlc.arg(run_id)::uuid AND c.id=sqlc.arg(conversation_id)::uuid
  AND c.user_id=sqlc.arg(user_id)::uuid;
