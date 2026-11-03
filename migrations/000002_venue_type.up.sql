ALTER TABLE lmsapp.restaurants
    ADD COLUMN venue_type VARCHAR(50) NOT NULL DEFAULT 'other';

CREATE INDEX idx_restaurants_venue_type ON lmsapp.restaurants (venue_type);

ALTER TABLE lmsapp.auth_details ALTER COLUMN login TYPE VARCHAR(100);
