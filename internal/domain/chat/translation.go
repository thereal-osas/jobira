package chat

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type TranslationProvider interface {
	Name() string
	Translate(ctx context.Context, content, targetLanguage string) (string, error)
}

type LanguagePreference struct {
	PreferredLanguage    string `json:"preferred_language"`
	AutomaticTranslation bool   `json:"automatic_translation"`
}

type TranslationService struct {
	db       *sql.DB
	provider TranslationProvider
}

func NewTranslationService(
	db *sql.DB,
	provider TranslationProvider,
) *TranslationService {
	return &TranslationService{
		db:       db,
		provider: provider,
	}
}

var languagePattern = regexp.MustCompile(
	`^[a-z]{2,3}(-[A-Z]{2})?$`,
)

func normalizeLanguage(value string) (string, error) {
	parts := strings.Split(strings.TrimSpace(value), "-")

	if len(parts) == 0 || len(parts) > 2 {
		return "", ErrInvalidInput
	}

	parts[0] = strings.ToLower(parts[0])

	if len(parts) == 2 {
		parts[1] = strings.ToUpper(parts[1])
	}

	language := strings.Join(parts, "-")

	if !languagePattern.MatchString(language) {
		return "", ErrInvalidInput
	}

	return language, nil
}

func translationHash(content string) string {
	hash := sha256.Sum256([]byte(content))
	return hex.EncodeToString(hash[:])
}

func (s *TranslationService) GetPreference(
	ctx context.Context, userID uint,
) (LanguagePreference, error) {
	preference := LanguagePreference{
		PreferredLanguage:    "en",
		AutomaticTranslation: false,
	}

	if userID == 0 {
		return preference, ErrInvalidInput
	}

	err := s.db.QueryRowContext(ctx, `
        SELECT
            COALESCE(p.preferred_language,'en'),
            COALESCE(p.automatic_translation,false)
        FROM users u
        LEFT JOIN chat_language_preferences p
            ON p.user_id=u.id
        WHERE u.id=$1
          AND u.account_status='active'
    `, userID).Scan(
		&preference.PreferredLanguage,
		&preference.AutomaticTranslation,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return preference, ErrForbidden
	}

	return preference, err
}

func (s *TranslationService) SavePreference(
	ctx context.Context, userID uint,
	preference LanguagePreference,
) (LanguagePreference, error) {
	if userID == 0 {
		return preference, ErrInvalidInput
	}

	language, err := normalizeLanguage(
		preference.PreferredLanguage,
	)

	if err != nil {
		return preference, err
	}

	preference.PreferredLanguage = language

	result, err := s.db.ExecContext(ctx, `
        INSERT INTO chat_language_preferences (
            user_id,preferred_language,
            automatic_translation
        )
        SELECT id,$2,$3
        FROM users
        WHERE id=$1
          AND account_status='active'
        ON CONFLICT (user_id)
        DO UPDATE SET
            preferred_language=EXCLUDED.preferred_language,
            automatic_translation=EXCLUDED.automatic_translation,
            updated_at=NOW()
    `, userID, language, preference.AutomaticTranslation)

	if err != nil {
		return preference, err
	}

	count, err := result.RowsAffected()

	if err != nil {
		return preference, err
	}

	if count != 1 {
		return preference, ErrForbidden
	}

	return preference, nil
}

func (s *TranslationService) DecorateMessages(
	ctx context.Context,
	userID uint,
	messages []Message,
) {
	if s == nil || userID == 0 || len(messages) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	preference, err := s.GetPreference(ctx, userID)

	if err != nil || !preference.AutomaticTranslation {
		return
	}

	for i := range messages {
		if ctx.Err() != nil {
			return
		}

		message := &messages[i]

		if message.SenderID == userID ||
			message.MessageType != "text" ||
			strings.TrimSpace(message.Content) == "" {
			continue
		}

		translated, err := s.translateMessage(
			ctx, userID, *message,
			preference.PreferredLanguage,
		)

		if err != nil || translated == "" {
			continue
		}

		message.TranslatedContent = &translated
		message.TranslationLanguage = &preference.PreferredLanguage
	}
}

func (s *TranslationService) translateMessage(
	ctx context.Context,
	userID uint,
	message Message,
	language string,
) (string, error) {
	var allowed bool

	err := s.db.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM messages m
            JOIN conversations c
              ON c.id=m.conversation_id
            JOIN users viewer
              ON viewer.id=$2
            JOIN users sender
              ON sender.id=m.sender_id
            WHERE m.id=$1
              AND m.conversation_id=$3
              AND m.sender_id<>$2
              AND m.sender_id IN (c.client_id,c.cleaner_id)
              AND $2 IN (c.client_id,c.cleaner_id)
              AND viewer.account_status='active'
              AND sender.account_status='active'
              AND c.status<>'blocked'
              AND m.message_type='text'
              AND m.content=$4
        )
    `, message.ID, userID,
		message.ConversationID, message.Content,
	).Scan(&allowed)

	if err != nil {
		return "", err
	}

	if !allowed {
		return "", ErrForbidden
	}

	hash := translationHash(message.Content)

	var translated string

	err = s.db.QueryRowContext(ctx, `
        SELECT translated_content
        FROM chat_message_translations
        WHERE message_id=$1
          AND target_language=$2
          AND source_content_hash=$3
    `, message.ID, language, hash).Scan(&translated)

	if err == nil {
		return translated, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	if s.provider == nil {
		return "", nil
	}

	providerName := strings.TrimSpace(s.provider.Name())

	if providerName == "" ||
		utf8.RuneCountInString(providerName) > 50 {
		return "", ErrInvalidInput
	}

	translated, err = s.provider.Translate(
		ctx, message.Content, language,
	)

	if err != nil {
		return "", err
	}

	translated = strings.TrimSpace(translated)

	if translated == "" ||
		!utf8.ValidString(translated) ||
		utf8.RuneCountInString(translated) > 16000 {
		return "", ErrInvalidInput
	}

	if translated == message.Content {
		return "", nil
	}

	_, err = s.db.ExecContext(ctx, `
        INSERT INTO chat_message_translations (
            message_id,target_language,
            translated_content,source_content_hash,
            provider
        )
        SELECT id,$2,$3,$4,$5
        FROM messages
        WHERE id=$1
          AND content=$6
          AND message_type='text'
        ON CONFLICT (message_id,target_language)
        DO UPDATE SET
            translated_content=EXCLUDED.translated_content,
            source_content_hash=EXCLUDED.source_content_hash,
            provider=EXCLUDED.provider,
            created_at=NOW()
    `, message.ID, language, translated,
		hash, providerName, message.Content)

	if err != nil {
		return "", err
	}

	return translated, nil
}
