package chat

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

type acceptanceTranslator struct {
	calls  int
	result string
	err    error
}

func (p *acceptanceTranslator) Name() string {
	return "acceptance-provider"
}

func (p *acceptanceTranslator) Translate(
	ctx context.Context, content, language string,
) (string, error) {
	p.calls++
	return p.result, p.err
}

func TestTranslationAcceptance(t *testing.T) {
	ctx := context.Background()

	message := Message{
		ID:             10,
		ConversationID: 20,
		SenderID:       30,
		MessageType:    "text",
		Content:        "Good morning",
	}

	t.Run("language_normalization", func(t *testing.T) {
		for input, want := range map[string]string{
			" EN ":  "en",
			"pt-br": "pt-BR",
			"FR":    "fr",
			"es":    "es",
		} {
			got, err := normalizeLanguage(input)
			if err != nil || got != want {
				t.Fatalf("language=%q err=%v", got, err)
			}
		}
	})

	t.Run("invalid_language_rejected", func(t *testing.T) {
		for _, input := range []string{
			"", "123", "en-US-extra", "english", "<script>",
		} {
			if _, err := normalizeLanguage(input); err == nil {
				t.Fatalf("accepted invalid language %q", input)
			}
		}
	})

	for _, scenario := range []string{
		"disabled_translation",
		"automatic_translation_original_preserved",
		"cached_translation_reused",
		"provider_failure_preserves_original",
		"unauthorized_translation_denied",
		"system_and_own_messages_excluded",
		"stale_cache_replaced",
		"unconfigured_provider_safe",
	} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			provider := &acceptanceTranslator{
				result: "Bonjour",
			}

			service := NewTranslationService(db, provider)

			enabled := scenario != "disabled_translation"

			mock.ExpectQuery("SELECT").
				WithArgs(uint(40)).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"preferred_language",
						"automatic_translation",
					}).AddRow("fr", enabled),
				)

			messages := []Message{message}
			wantTranslation := false
			wantCalls := 0

			if scenario == "system_and_own_messages_excluded" {
				messages = []Message{
					{
						ID:          11,
						SenderID:    30,
						MessageType: "system",
						Content:     "structured agreement",
					},
					{
						ID:          12,
						SenderID:    40,
						MessageType: "text",
						Content:     "my message",
					},
					{
						ID:          13,
						SenderID:    30,
						MessageType: "image",
						Content:     "image reference",
					},
				}
			} else if enabled {
				allowed := scenario != "unauthorized_translation_denied"

				mock.ExpectQuery("SELECT EXISTS").
					WithArgs(
						message.ID, uint(40),
						message.ConversationID,
						message.Content,
					).
					WillReturnRows(
						sqlmock.NewRows([]string{
							"allowed",
						}).AddRow(allowed),
					)

				if allowed {
					cache := mock.ExpectQuery(
						"SELECT translated_content",
					).WithArgs(
						message.ID, "fr",
						translationHash(message.Content),
					)

					if scenario == "cached_translation_reused" {
						cache.WillReturnRows(
							sqlmock.NewRows([]string{
								"translated_content",
							}).AddRow("Bonjour"),
						)
						wantTranslation = true
					} else {
						cache.WillReturnError(sql.ErrNoRows)

						switch scenario {
						case "unconfigured_provider_safe":
							service.provider = nil

						case "provider_failure_preserves_original":
							provider.err = errors.New(
								"provider unavailable",
							)
							wantCalls = 1

						default:
							wantCalls = 1
							wantTranslation = true

							mock.ExpectExec(
								"INSERT INTO chat_message_translations",
							).WithArgs(
								message.ID, "fr", "Bonjour",
								translationHash(message.Content),
								provider.Name(),
								message.Content,
							).WillReturnResult(
								sqlmock.NewResult(0, 1),
							)
						}
					}
				}
			}

			originals := make([]string, len(messages))

			for i := range messages {
				originals[i] = messages[i].Content
			}

			service.DecorateMessages(
				ctx, 40, messages,
			)

			for i := range messages {
				if messages[i].Content != originals[i] {
					t.Fatal("original message changed")
				}

				if wantTranslation {
					if messages[i].TranslatedContent == nil ||
						*messages[i].TranslatedContent != "Bonjour" ||
						messages[i].TranslationLanguage == nil ||
						*messages[i].TranslationLanguage != "fr" {
						t.Fatal("expected translated response")
					}
				} else if messages[i].TranslatedContent != nil ||
					messages[i].TranslationLanguage != nil {
					t.Fatal("unexpected translation")
				}
			}

			if provider.calls != wantCalls {
				t.Fatalf(
					"provider calls=%d expected=%d",
					provider.calls, wantCalls,
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
