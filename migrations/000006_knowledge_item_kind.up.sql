ALTER TABLE lmsapp.dishes
    ADD COLUMN item_type VARCHAR(20) NOT NULL DEFAULT 'recipe',
    ADD CONSTRAINT dishes_item_type_check CHECK (item_type IN ('recipe', 'service', 'information'));

CREATE INDEX idx_dishes_restaurant_type ON lmsapp.dishes (restaurant_id, item_type);
