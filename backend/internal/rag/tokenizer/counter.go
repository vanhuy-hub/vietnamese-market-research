package tokenizer

import (
	"fmt"

	tiktoken "github.com/tiktoken-go/tokenizer"
)

type Counter struct {
	codec tiktoken.Codec
}

func NewCounter() (*Counter, error) {
	codec, err := tiktoken.Get(tiktoken.Cl100kBase)
	if err != nil {
		return nil, fmt.Errorf("create cl100k tokenizer: %w", err)
	}

	return &Counter{
		codec: codec,
	}, nil
}

func (counter *Counter) Count(text string) (int, error) {
	count, err := counter.codec.Count(text)
	if err != nil {
		return 0, fmt.Errorf("count tokens: %w", err)
	}

	return count, nil
}
