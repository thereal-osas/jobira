package chat

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/translate"
)

type amazonTranslateClient interface {
	TranslateText(
		context.Context,
		*translate.TranslateTextInput,
		...func(*translate.Options),
	) (*translate.TranslateTextOutput, error)
}

type AmazonTranslationProvider struct {
	client amazonTranslateClient
}

var _ TranslationProvider = (*AmazonTranslationProvider)(nil)

func NewAmazonTranslationProvider(
	client amazonTranslateClient,
) *AmazonTranslationProvider {
	return &AmazonTranslationProvider{client: client}
}

func (p *AmazonTranslationProvider) Name() string {
	return "amazon_translate"
}

func (p *AmazonTranslationProvider) Translate(
	ctx context.Context,
	content, targetLanguage string,
) (string, error) {
	if p == nil || p.client == nil {
		return "", errors.New("translation provider unavailable")
	}

	language, err := normalizeLanguage(targetLanguage)
	if err != nil {
		return "", err
	}

	if strings.TrimSpace(content) == "" ||
		!utf8.ValidString(content) ||
		len(content) > 10000 {
		return "", ErrInvalidInput
	}

	result, err := p.client.TranslateText(
		ctx,
		&translate.TranslateTextInput{
			Text:               aws.String(content),
			SourceLanguageCode: aws.String("auto"),
			TargetLanguageCode: aws.String(language),
		},
	)

	if err != nil {
		return "", err
	}

	if result == nil ||
		strings.TrimSpace(aws.ToString(result.TranslatedText)) == "" {
		return "", errors.New("empty translation response")
	}

	return aws.ToString(result.TranslatedText), nil
}
