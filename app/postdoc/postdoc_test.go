package postdoc_test

import (
	"testing"

	"github.com/goplease-game/content-server/app/postdoc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToHTML(t *testing.T) {
	cases := map[string]struct {
		md   string
		want string
	}{
		"paragraphs": {
			md:   "One\ntwo\n\nThree",
			want: "<p>One\ntwo</p>\n<p>Three</p>",
		},
		"line break": {
			md:   "One\\\ntwo",
			want: "<p>One<br/>\ntwo</p>",
		},
		"headings": {
			md:   "# One\n## Two\n### Three",
			want: "<h1>One</h1>\n<h2>Two</h2>\n<h3>Three</h3>",
		},
		"rule": {
			md:   "a\n\n---\n\nb",
			want: "<p>a</p>\n<hr/>\n<p>b</p>",
		},
		"lists": {
			md:   "- a\n- b\n  1. c\n  2. d",
			want: "<ul><li>a</li><li>b\n<ol><li>c</li><li>d</li></ol>\n</li></ul>",
		},
		"loose list": {
			md:   "- a\n\n- b",
			want: "<ul><li>\n<p>a</p>\n</li><li>\n<p>b</p>\n</li></ul>",
		},
		"bold": {
			md:   "**a** and __b__",
			want: "<p><strong>a</strong> and <strong>b</strong></p>",
		},
		"link": {
			md:   `[site](https://gopl.dev/ "Title")`,
			want: `<p><a href="https://gopl.dev/">site</a></p>`,
		},
		"colour": {
			md:   `<span style="color: #E5A50A;">gold</span> and <span style="color:#f00">red</span>`,
			want: `<p><span style="color:#e5a50a">gold</span> and <span style="color:#ff0000">red</span></p>`,
		},
		"colour on a line of its own": {
			md:   `<span style="color:#00ff00">green</span>`,
			want: `<p><span style="color:#00ff00">green</span></p>`,
		},
		"bold link in colour": {
			md:   `<span style="color:#00ff00">**[x](http://a.b)**</span>`,
			want: `<p><span style="color:#00ff00"><strong><a href="http://a.b">x</a></strong></span></p>`,
		},
		"html bold": {
			md:   "<b>a</b>",
			want: "<p><strong>a</strong></p>",
		},
		"comment": {
			md:   "a <!-- note --> b",
			want: "<p>a  b</p>",
		},
		"escaped": {
			md:   "1 < 2 & 3",
			want: "<p>1 &lt; 2 &amp; 3</p>",
		},
		// The parser moves what cannot nest out, and empty markup goes.
		"link in link": {
			md:   `<a href="https://a.b">x <a href="https://c.d">y</a></a>`,
			want: `<p><a href="https://a.b">x </a><a href="https://c.d">y</a></p>`,
		},
		"block in inline": {
			md:   `<strong><hr></strong>`,
			want: `<hr/>`,
		},
		"entities": {
			md:   "a &lt;b&gt; &amp; c",
			want: "<p>a &lt;b&gt; &amp; c</p>",
		},
		"empty": {
			md:   "  \n",
			want: "",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := postdoc.ToHTML(c.md)
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

func TestToHTMLRefuses(t *testing.T) {
	cases := map[string]string{
		"italic":           "*a*",
		"code":             "`a`",
		"code block":       "    code",
		"fenced code":      "```\ncode\n```",
		"quote":            "> a",
		"image":            "![a](https://a.b/c.png)",
		"h4":               "#### a",
		"script":           "<script>alert(1)</script>",
		"div":              "<div>a</div>",
		"relative link":    "[a](/path)",
		"javascript link":  "[a](javascript:alert(1))",
		"mail link":        "<mailto:a@b.c>",
		"other style":      `<span style="font-size:40px">a</span>`,
		"named colour":     `<span style="color:red">a</span>`,
		"span no style":    `<span>a</span>`,
		"onclick":          `<strong onclick="x()">a</strong>`,
		"class":            `<span class="x" style="color:#fff">a</span>`,
		"item out of list": `<li>a</li>`,
		"text in list":     `<ul>a<li>b</li></ul>`,
		"iframe":           `<iframe src="https://a.b"></iframe>`,
	}
	for name, md := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := postdoc.ToHTML(md)
			require.Error(t, err)

			var docErr *postdoc.Error
			assert.ErrorAs(t, err, &docErr, "an error for the admin")
		})
	}
}
