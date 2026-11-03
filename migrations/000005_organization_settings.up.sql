CREATE TABLE lmsapp.organization_settings (
    organization_id UUID PRIMARY KEY REFERENCES lmsapp.restaurants(id) ON DELETE CASCADE,
    locale VARCHAR(35) NOT NULL DEFAULT 'ru-RU' CHECK (locale ~ '^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$'),
    timezone VARCHAR(64) NOT NULL DEFAULT 'UTC' CHECK (char_length(timezone) BETWEEN 1 AND 64),
    email_notifications BOOLEAN NOT NULL DEFAULT true,
    in_app_notifications BOOLEAN NOT NULL DEFAULT true,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
