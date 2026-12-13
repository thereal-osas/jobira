package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/translate"
)

type amazonTranslateStub struct {
	calls  int
	input  *translate.TranslateTextInput
	output *translate.TranslateTextOutput
	err    error
}

func (s *amazonTranslateStub) TranslateText(
	ctx context.Context,
	input *translate.TranslateTextInput,
	opts ...func(*translate.Options),
) (*translate.TranslateTextOutput, error) {
	s.calls++
	s.input = input
	return s.output, s.err
}

func TestAmazonTranslationProvider(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		language    string
		output      *translate.TranslateTextOutput
		providerErr error
		wantErr     bool
		wantCalls   int
	}{
		{
			name:     "successful translation",
			content:  "Hello",
			language: "fr",
			output: &translate.TranslateTextOutput{
				TranslatedText: aws.String("Bonjour"),
			},
			wantCalls: 1,
		},
		{
			name:        "provider failure",
			content:     "Hello",
			language:    "fr",
			providerErr: errors.New("unavailable"),
			wantErr:     true,
			wantCalls:   1,
		},
		{
			name:     "invalid language",
			content:  "Hello",
			language: "invalid!",
			wantErr:  true,
		},
		{
			name:     "empty content",
			content:  " ",
			language: "fr",
			wantErr:  true,
		},
		{
			name:     "oversized content",
			content:  strings.Repeat("a", 10001),
			language: "fr",
			wantErr:  true,
		},
		{
			name:     "invalid UTF8",
			content:  string([]byte{255}),
			language: "fr",
			wantErr:  true,
		},
		{
			name:      "nil response",
			content:   "Hello",
			language:  "fr",
			wantErr:   true,
			wantCalls: 1,
		},
		{
			name:      "empty response",
			content:   "Hello",
			language:  "fr",
			output:    &translate.TranslateTextOutput{},
			wantErr:   true,
			wantCalls: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &amazonTranslateStub{
				output: tc.output,
				err:    tc.providerErr,
			}

			provider := NewAmazonTranslationProvider(stub)

			result, err := provider.Translate(
				context.Background(),
				tc.content,
				tc.language,
			)

			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if stub.calls != tc.wantCalls {
				t.Fatalf("unexpected provider calls: %d", stub.calls)
			}

			if !tc.wantErr {
				if result != "Bonjour" {
					t.Fatalf("unexpected translation: %q", result)
				}

				if aws.ToString(stub.input.SourceLanguageCode) != "auto" ||
					aws.ToString(stub.input.TargetLanguageCode) != "fr" ||
					aws.ToString(stub.input.Text) != tc.content {
					t.Fatal("incorrect provider request")
				}
			}
		})
	}

	t.Run("missing provider", func(t *testing.T) {
		provider := NewAmazonTranslationProvider(nil)

		if _, err := provider.Translate(
			context.Background(), "Hello", "fr",
		); err == nil {
			t.Fatal("expected provider unavailable")
		}
	})

	t.Run("provider identity", func(t *testing.T) {
		provider := NewAmazonTranslationProvider(nil)

		if provider.Name() != "amazon_translate" {
			t.Fatal("incorrect provider identity")
		}
	})
}
