CREATE TABLE feedback_feature_deliveries (
    request_id uuid PRIMARY KEY,
    payload_hash bytea NOT NULL,
    product_id text NOT NULL,
    inbox_item_id text,
    accepted_at timestamptz NOT NULL DEFAULT now()
);
