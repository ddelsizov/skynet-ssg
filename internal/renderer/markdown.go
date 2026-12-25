package renderer

import (
	"html"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/util"
)

// noStyle: the colours come from the theme, through classes.
var noStyle = styles.Register(chroma.MustNewStyle("none", chroma.StyleEntries{}))

func newMarkdown() goldmark.Markdown {
	return goldmark.New(goldmark.WithExtensions(
		emoji.Emoji,
		extension.Table,
		extension.Strikethrough,
		extension.TaskList,
		highlighting.NewHighlighting(
			highlighting.WithCustomStyle(noStyle),
			highlighting.WithFormatOptions(chromahtml.WithClasses(true), chromahtml.PreventSurroundingPre(true)),
			highlighting.WithWrapperRenderer(wrapCode),
		),
	))
}

// wrapCode writes the same tags as plain goldmark, so that scripts that look for
// language-* classes keep working, plus a class for the theme.
func wrapCode(w util.BufWriter, c highlighting.CodeBlockContext, entering bool) {
	if !entering {
		_, _ = w.WriteString("</code></pre>\n")
		return
	}
	if c.Highlighted() {
		_, _ = w.WriteString(`<pre class="chroma"><code`)
	} else {
		_, _ = w.WriteString(`<pre><code`)
	}
	if lang, ok := c.Language(); ok && len(lang) > 0 {
		_, _ = w.WriteString(` class="language-` + html.EscapeString(string(lang)) + `"`)
	}
	_, _ = w.WriteString(">")
}
