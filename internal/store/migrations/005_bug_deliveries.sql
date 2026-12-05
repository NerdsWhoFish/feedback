CREATE TABLE feedback_bug_deliveries (
    request_id uuid PRIMARY KEY,
    payload_hash bytea NOT NULL,
    repository text NOT NULL,
    issue_number integer CHECK (issue_number > 0),
    accepted_at timestamptz NOT NULL DEFAULT now()
);
