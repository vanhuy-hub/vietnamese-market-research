package legal

type Document struct {
	ID       string
	Number   string
	Title    string
	Text     string
	Preamble string
	Articles []Article
	Pages    []PageSpan

	PreambleStart int
	PreambleEnd   int
}

type Article struct {
	Number  string
	Title   string
	RawText string
	Body    string
	Intro   string
	Clauses []Clause

	SourceStart int
	SourceEnd   int
}

type Clause struct {
	Number  string
	RawText string
	Body    string
	Intro   string
	Points  []Point

	SourceStart int
	SourceEnd   int
}

type Point struct {
	Label   string
	RawText string

	SourceStart int
	SourceEnd   int
}
type PageSpan struct {
	Number      int
	StartOffset int
	EndOffset   int
}
