-- Existing evaluator accounts have no email. Keep their fleet separate from signed-up riders.
ALTER TABLE users ADD COLUMN dispatch_pool uuid GENERATED ALWAYS AS (
    CASE WHEN workspace IS NULL AND email IS NOT NULL
         THEN '00000000-0000-4000-8000-000000000002'::uuid ELSE workspace END
) STORED;

ALTER TABLE restaurants
    ADD COLUMN display_name text,
    ADD COLUMN pickup_address text,
    ADD COLUMN menu jsonb,
    ADD COLUMN accepting boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT published_menu CHECK (NOT accepting OR
      (display_name IS NOT NULL AND pickup_address IS NOT NULL AND menu IS NOT NULL
       AND jsonb_array_length(menu) BETWEEN 1 AND 20));

-- Snapshot the names and addresses so later edits never rewrite the receipt.
ALTER TABLE orders
    ADD COLUMN restaurant_name text,
    ADD COLUMN pickup_address text,
    ADD COLUMN delivery_address text;
