DROP INDEX IF EXISTS lmsapp.idx_dishes_restaurant_type;

ALTER TABLE lmsapp.dishes
    DROP CONSTRAINT IF EXISTS dishes_item_type_check,
    DROP COLUMN IF EXISTS item_type;
