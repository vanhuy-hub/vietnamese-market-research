package rag_embed

import (
	"context"
	"fmt"
)

func embedBatch(
	ctx context.Context,
	client *geminiEmbeddingClient,
	batch []preparedChunk,
) (map[string][]float32, error) {
	inputs := make([]string, 0, len(batch))
	for _, item := range batch {
		inputs = append(inputs, documentEmbeddingInput(item.Chunk))
	}

	vectors, err := client.Embed(ctx, inputs)
	if err != nil {
		return nil, err
	}
	if len(vectors) != len(batch) {
		return nil, fmt.Errorf("embedding API returned %d vectors for %d inputs", len(vectors), len(batch))
	}

	result := make(map[string][]float32, len(batch))
	for index, vector := range vectors {
		if len(vector) != embeddingDimensions {
			return nil, fmt.Errorf("chunk %q returned %d dimensions, expected %d",
				batch[index].Chunk.ID, len(vector), embeddingDimensions)
		}
		result[batch[index].Chunk.ID] = vector
	}
	return result, nil
}
