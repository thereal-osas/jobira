DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM chat_language_preferences)
       OR EXISTS (SELECT 1 FROM chat_message_translations)
    THEN
        RAISE EXCEPTION
            'Cannot remove populated chat translation tables';
    END IF;
END $$;

DROP TABLE chat_message_translations;
DROP TABLE chat_language_preferences;