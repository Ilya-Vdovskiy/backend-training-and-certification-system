ALTER TABLE lmsapp.users
    ALTER COLUMN email DROP NOT NULL,
    ADD CONSTRAINT users_staff_email_required CHECK (role = 'employee' OR email IS NOT NULL);
