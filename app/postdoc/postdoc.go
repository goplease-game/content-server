// Package postdoc turns the Markdown an admin writes in a post into
// the HTML the game client renders. The client draws only a small set of
// tags, so the HTML is checked against it, and anything else is refused
// with a message saying what to write instead.
//
// What the client draws:
//
//   - paragraphs: <p>, line breaks: <br>
//   - headings: <h1>, <h2>, <h3>
//   - rules: <hr>
//   - lists: <ul>, <ol>, <li>, nested too
//   - bold: <strong> (<b> is kept as <strong>)
//   - links: <a href="https://…">
//   - colour: <span style="color:#rrggbb">, written as such in the Markdown
package postdoc

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Error tells what in the Markdown the client cannot render.
type Error struct {
	msg string
}

func (e *Error) Error() string {
	return e.msg
}

func errorf(format string, args ...any) error {
	return &Error{msg: fmt.Sprintf(format, args...)}
}

// md renders CommonMark, keeping the HTML written in it: the colour spans.
// Whatever else that lets through is refused by the check after.
var md = goldmark.New(goldmark.WithRendererOptions(gmhtml.WithUnsafe()))

// ToHTML renders the Markdown into the HTML the client draws. It returns
// an *Error if the Markdown uses what the client cannot draw.
func ToHTML(source string) (string, error) {
	var buf bytes.Buffer
	err := md.Convert([]byte(source), &buf)
	if err != nil {
		return "", fmt.Errorf("render markdown: %w", err)
	}

	return Clean(buf.String())
}

// Clean checks that the HTML uses only what the client draws and returns
// it in a canonical form: <b> as <strong>, colours as "color:#rrggbb",
// comments and a link's title left out.
func Clean(src string) (string, error) {
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(src), body)
	if err != nil {
		return "", fmt.Errorf("parse html: %w", err)
	}

	var out bytes.Buffer
	for _, n := range nodes {
		n, err = clean(n, ctxTop)
		if err != nil {
			return "", err
		}
		if n == nil {
			continue
		}

		err = html.Render(&out, n)
		if err != nil {
			return "", fmt.Errorf("render html: %w", err)
		}
	}

	return strings.TrimSpace(out.String()), nil
}

// context is where a node is: it decides what may be in it.
type context int

const (
	// ctxTop is the document itself: blocks and inline content.
	ctxTop context = iota
	// ctxItem is in a list item: as at the top, it may hold blocks.
	ctxItem
	// ctxList is directly in <ul> or <ol>: only <li>.
	ctxList
	// ctxInline is in a paragraph, a heading or inline markup: only text
	// and inline markup.
	ctxInline
	// ctxLink is in a link: as inline, but no link in it.
	ctxLink
)

const supported = "paragraphs, headings (#, ##, ###), lists, rules (---), " +
	"**bold**, [links](https://…) and <span style=\"color:#rrggbb\">colour</span>"

// unsupported names what the client cannot draw, as an admin would know
// it from the Markdown.
var unsupported = map[string]string{
	"em":         "italic (*text*)",
	"i":          "italic",
	"code":       "code (`text`)",
	"pre":        "code blocks",
	"blockquote": "quotes (>)",
	"img":        "images",
	"h4":         "headings below ###",
	"h5":         "headings below ###",
	"h6":         "headings below ###",
	"table":      "tables",
}

// clean checks n and what is in it, in ctx, and returns it cleaned up; nil
// if it is left out.
func clean(n *html.Node, ctx context) (*html.Node, error) {
	switch n.Type {
	case html.CommentNode:
		return nil, nil
	case html.TextNode:
		if ctx == ctxList {
			if strings.TrimSpace(n.Data) != "" {
				return nil, errorf("text in a list must be in its items")
			}
			return nil, nil
		}
		return &html.Node{Type: html.TextNode, Data: n.Data}, nil
	case html.ElementNode:
	default:
		return nil, errorf("unexpected %s in the text", nodeKind(n.Type))
	}

	tag := n.Data
	inner, err := innerContext(tag, ctx)
	if err != nil {
		return nil, err
	}

	attrs, err := cleanAttrs(n)
	if err != nil {
		return nil, err
	}

	out := &html.Node{Type: html.ElementNode, Data: tag, DataAtom: n.DataAtom, Attr: attrs}
	if tag == "b" {
		out.Data, out.DataAtom = "strong", atom.Strong
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		cc, err := clean(c, inner)
		if err != nil {
			return nil, err
		}
		if cc != nil {
			out.AppendChild(cc)
		}
	}

	// Markup around nothing, as the parser leaves it when it moves a block
	// out of inline markup, is left out: there is nothing to draw. A list
	// item is kept, as its marker shows.
	if out.FirstChild == nil && tag != "hr" && tag != "br" && tag != "li" {
		return nil, nil
	}

	return out, nil
}

// innerContext checks that the element tag may be in ctx and returns the
// context of what is in it.
func innerContext(tag string, ctx context) (context, error) {
	if what, ok := unsupported[tag]; ok {
		return 0, errorf("%s: not supported. Use %s", what, supported)
	}

	switch tag {
	case "p", "h1", "h2", "h3":
		if !isBlockContext(ctx) {
			return 0, errorf("<%s> must not be inside inline markup", tag)
		}
		return ctxInline, nil
	case "hr":
		if !isBlockContext(ctx) {
			return 0, errorf("a rule must not be inside inline markup")
		}
		return ctxInline, nil
	case "ul", "ol":
		if !isBlockContext(ctx) {
			return 0, errorf("a list must not be inside inline markup")
		}
		return ctxList, nil
	case "li":
		if ctx != ctxList {
			return 0, errorf("a list item must be in a list")
		}
		return ctxItem, nil
	}

	// What is left is inline.
	if ctx == ctxList {
		return 0, errorf("text in a list must be in its items")
	}

	switch tag {
	case "br":
		return ctxInline, nil
	case "strong", "b", tagSpan:
		if ctx == ctxLink {
			return ctxLink, nil
		}
		return ctxInline, nil
	case tagA:
		if ctx == ctxLink {
			return 0, errorf("a link must not be inside a link")
		}
		return ctxLink, nil
	default:
		return 0, errorf("<%s>: not supported. Use %s", tag, supported)
	}
}

const (
	tagA    = "a"
	tagSpan = "span"
)

func isBlockContext(ctx context) bool {
	return ctx == ctxTop || ctx == ctxItem
}

// colorRe matches a colour style, such as "color: #E5A50A;".
var colorRe = regexp.MustCompile(`^\s*color\s*:\s*#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})\s*;?\s*$`)

// cleanAttrs returns the attributes of n the client uses, checked.
func cleanAttrs(n *html.Node) ([]html.Attribute, error) {
	var attrs []html.Attribute
	for _, a := range n.Attr {
		switch {
		case n.Data == tagA && a.Key == "href":
			href := strings.TrimSpace(a.Val)
			lower := strings.ToLower(href)
			if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
				return nil, errorf("link %q must start with https:// or http://", href)
			}
			attrs = append(attrs, html.Attribute{Key: "href", Val: href})
		case n.Data == tagA && a.Key == "title":
			// The client shows no titles.
		case n.Data == tagSpan && a.Key == "style":
			m := colorRe.FindStringSubmatch(a.Val)
			if m == nil {
				return nil, errorf("style %q is not supported: a span may only set a colour, as color:#rrggbb", a.Val)
			}
			attrs = append(attrs, html.Attribute{Key: "style", Val: "color:#" + longHex(strings.ToLower(m[1]))})
		default:
			return nil, errorf("attribute %q of <%s> is not supported", a.Key, n.Data)
		}
	}

	if n.Data == tagA && len(attrs) == 0 {
		return nil, errorf("a link must have an address")
	}
	if n.Data == tagSpan && len(attrs) == 0 {
		return nil, errorf("a span must set a colour, as style=\"color:#rrggbb\"")
	}

	return attrs, nil
}

// longHex turns a 3-digit hex colour into its 6-digit form.
func longHex(h string) string {
	if len(h) != 3 { //nolint:mnd
		return h
	}

	return string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
}

func nodeKind(t html.NodeType) string {
	switch t {
	case html.DoctypeNode:
		return "doctype"
	case html.DocumentNode:
		return "document"
	case html.RawNode:
		return "raw content"
	default:
		return "content"
	}
}
