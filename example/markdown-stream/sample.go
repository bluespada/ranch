package main

import "strings"

// sampleMarkdown is the document streamed into the view. It exercises headings,
// inline styles, a table, a fenced code block, a quote, and a list.
var sampleMarkdown = strings.Join([]string{
	"# ranch markdown stream",
	"",
	"A **manual parser** renders headings, *emphasis*, `inline code`, and [links](https://example.com) as the source arrives.",
	"",
	"## Table",
	"",
	"| Feature | Status |",
	"| --- | --- |",
	"| heading | **done** |",
	"| bold text | done |",
	"| table | streaming |",
	"",
	"## Code",
	"",
	"```go",
	"func Render() ranch.Element {",
	"    return markdownView{}",
	"}",
	"```",
	"",
	"> Streaming updates the source only;",
	"> the element parses it again each frame.",
	"",
	"- Parse blocks",
	"- Wrap styled spans",
	"- Paint through a Painter",
}, "\n")

// sampleRunes is the streamed document as runes, so chunks never split a UTF-8
// sequence.
var sampleRunes = []rune(sampleMarkdown)
