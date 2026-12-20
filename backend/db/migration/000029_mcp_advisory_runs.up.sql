BEGIN;

CREATE TABLE chat.advisory_runs (
    id uuid PRIMARY KEY,
    conversation_id uuid NOT NULL REFERENCES chat.conversations(id) ON DELETE CASCADE,
    assistant_message_id bigint NOT NULL UNIQUE REFERENCES chat.messages(id) ON DELETE CASCADE,
    question text NOT NULL,
    brief_json jsonb NOT NULL CHECK (jsonb_typeof(brief_json) = 'object'),
    profile_code text NOT NULL DEFAULT '',
    profile_version text NOT NULL DEFAULT '',
    boundary_code text NOT NULL DEFAULT '',
    data_year smallint CHECK (data_year BETWEEN 1800 AND 2200),
    legal_as_of date,
    evidence_json jsonb NOT NULL CHECK (jsonb_typeof(evidence_json) = 'array'),
    scores_json jsonb NOT NULL CHECK (jsonb_typeof(scores_json) = 'array'),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX advisory_runs_by_conversation ON chat.advisory_runs(conversation_id, created_at DESC, id DESC);

CREATE TABLE chat.advisory_candidate_results (
    run_id uuid NOT NULL REFERENCES chat.advisory_runs(id) ON DELETE CASCADE,
    ordinal integer NOT NULL CHECK (ordinal BETWEEN 1 AND 4),
    candidate_name text NOT NULL CHECK (btrim(candidate_name) <> ''),
    assessment_json jsonb NOT NULL CHECK (jsonb_typeof(assessment_json) = 'object'),
    PRIMARY KEY (run_id, ordinal)
);

COMMIT;
