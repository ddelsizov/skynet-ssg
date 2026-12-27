package renderer

import (
	"bytes"
	"fmt"
	"html"
	"sync"
	"unicode"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

func newMarkdown() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			emoji.Emoji,
			extension.Table,
			extension.Strikethrough,
			extension.TaskList,
			extension.Linkify,
			extension.Footnote,
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(codeBlocks{}, 200))),
	)
}

// convert renders Markdown to HTML.
func convert(md goldmark.Markdown, source string, w *bytes.Buffer) error {
	return md.Convert([]byte(source), w, parser.WithContext(parser.NewContext(parser.WithIDs(headingIDs{mainID: true}))))
}

// mainID is the id of the main element in the built-in base.html.
const mainID = "main"

// headingIDs makes the ids of headings and remembers the ones in use. Unlike
// those of goldmark they keep letters of every script.
type headingIDs map[string]bool

func (ids headingIDs) Generate(value []byte, _ ast.NodeKind) []byte {
	var b bytes.Buffer
	for _, r := range string(bytes.ToLower(bytes.TrimSpace(value))) {
		switch {
		case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
			b.WriteRune(r)
		case unicode.IsSpace(r), r == '-', r == '_':
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		b.WriteString("heading")
	}
	id := b.String()
	for i := 1; ids[id]; i++ {
		id = fmt.Sprintf("%s-%d", &b, i)
	}
	ids[id] = true
	return []byte(id)
}

func (ids headingIDs) Put(value []byte) { ids[string(value)] = true }

// noStyle: the colours come from the theme, through classes.
var noStyle = styles.Register(chroma.MustNewStyle("none", chroma.StyleEntries{}))

var codeFormatter = chromahtml.New(chromahtml.WithClasses(true), chromahtml.PreventSurroundingPre(true))

// lexerCache holds the coalesced lexer of each language, so that the registry
// is not scanned and the lexer not wrapped again for every code block. A nil
// entry means the language is unknown.
var lexerCache = struct {
	sync.Mutex
	byLang map[string]chroma.Lexer
}{byLang: make(map[string]chroma.Lexer)}

// cachedLexer returns the coalesced lexer for language, or nil if unknown.
func cachedLexer(language string) chroma.Lexer {
	lexerCache.Lock()
	defer lexerCache.Unlock()
	if l, ok := lexerCache.byLang[language]; ok {
		return l
	}
	var l chroma.Lexer
	if lexer := lexers.Get(language); lexer != nil {
		l = chroma.Coalesce(lexer)
	}
	lexerCache.byLang[language] = l
	return l
}

// codeBlocks renders fenced code blocks, highlighted if the language is known.
// The tags are those of plain goldmark, so that scripts that look for
// language-* classes work, plus a class for the theme.
type codeBlocks struct{}

func (codeBlocks) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, renderCodeBlock)
}

func renderCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)
	code := string(n.Lines().Value(source))
	language := string(n.Language(source))

	var tokens chroma.Iterator
	if l := cachedLexer(language); language != "" && l != nil {
		if it, err := l.Tokenise(nil, code); err == nil {
			tokens = it
		}
	}

	_, _ = w.WriteString("<pre")
	if tokens != nil {
		_, _ = w.WriteString(` class="chroma"`)
	}
	_, _ = w.WriteString("><code")
	if language != "" {
		_, _ = w.WriteString(` class="language-` + html.EscapeString(language) + `"`)
	}
	_, _ = w.WriteString(">")
	if tokens != nil {
		if err := codeFormatter.Format(w, noStyle, tokens); err != nil {
			return ast.WalkStop, err
		}
	} else {
		_, _ = w.Write(util.EscapeHTML([]byte(code)))
	}
	_, _ = w.WriteString("</code></pre>\n")
	return ast.WalkContinue, nil
}
