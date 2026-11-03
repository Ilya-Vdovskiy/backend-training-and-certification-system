DROP INDEX IF EXISTS lmsapp.idx_restaurants_venue_type;
ALTER TABLE lmsapp.restaurants DROP COLUMN IF EXISTS venue_type;
ALTER TABLE lmsapp.auth_details ALTER COLUMN login TYPE VARCHAR(20);
