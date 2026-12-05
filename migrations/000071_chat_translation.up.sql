CREATE TABLE chat_language_preferences (
    user_id BIGINT PRIMARY KEY
        REFERENCES users(id) ON DELETE CASCADE,

    preferred_language VARCHAR(16) NOT NULL,

    automatic_translation BOOLEAN NOT NULL DEFAULT FALSE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chat_language_format_check
        CHECK (
            preferred_language ~ '^[a-z]{2,3}(-[A-Z]{2})?$'
        )
);

CREATE TABLE chat_message_translations (
    message_id BIGINT NOT NULL
        REFERENCES messages(id) ON DELETE CASCADE,

    target_language VARCHAR(16) NOT NULL,

    translated_content TEXT NOT NULL,

    source_content_hash VARCHAR(64) NOT NULL,

    provider VARCHAR(50) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (message_id, target_language),

    CONSTRAINT chat_translation_language_check
        CHECK (
            target_language ~ '^[a-z]{2,3}(-[A-Z]{2})?$'
        ),

    CONSTRAINT chat_translation_content_check
        CHECK (
            char_length(translated_content) BETWEEN 1 AND 16000
        ),

    CONSTRAINT chat_translation_hash_check
        CHECK (
            source_content_hash ~ '^[a-f0-9]{64}$'
        ),

    CONSTRAINT chat_translation_provider_check
        CHECK (
            char_length(trim(provider)) BETWEEN 1 AND 50
        )
);