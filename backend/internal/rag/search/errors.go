package search

type ClarificationError struct {
	Message string
}

func (e *ClarificationError) Error() string {
	return e.Message
}
