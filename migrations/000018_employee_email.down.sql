-- Populate real email addresses for existing accounts before restoring NOT NULL.
ALTER TABLE lmsapp.users
    DROP CONSTRAINT users_staff_email_required,
    ALTER COLUMN email SET NOT NULL;
