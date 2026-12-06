package agent

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitAndFormatMessage(t *testing.T) {
	assert := assert.New(t)
	const open = "<span style='font-family: monospace;'>"
	const end = "</span>"
	type test struct {
		name string
		msg  string
		want string
	}
	tests := []test{
		{"plain", "The step succeeded", open + "The step succeeded" + end},
		{"empty", "", open + end},
		{
			"executed as and sqlstate",
			`Executed as user: NT SERVICE\SQLAgent$SQL2016. Divide by zero error encountered. [SQLSTATE 22012] (Error 8134).  The step failed.`,
			open + `Executed as user: NT SERVICE\SQLAgent$SQL2016. <br>Divide by zero error encountered. ` +
				`<span style='color: silver;'>[SQLSTATE 22012] (Error 8134).  </span><br>The step failed.` + end,
		},
		{
			"script tag",
			`Executed as user: sa. <script>alert(1)</script> [SQLSTATE 42000] (Error 50000).`,
			open + `Executed as user: sa. <br>&lt;script&gt;alert(1)&lt;/script&gt; ` +
				`<span style='color: silver;'>[SQLSTATE 42000] (Error 50000).</span><br>` + end,
		},
		{
			"conversion error echoing data",
			`Conversion failed when converting the varchar value '<img src=x onerror=alert(1)>' to data type int.`,
			open + `Conversion failed when converting the varchar value &#39;&lt;img src=x onerror=alert(1)&gt;&#39; to data type int.` + end,
		},
		{
			"closing the wrapper span",
			`</span><a href="javascript:alert(1)">x</a> & more`,
			open + `&lt;/span&gt;&lt;a href=&#34;javascript:alert(1)&#34;&gt;x&lt;/a&gt; &amp; more` + end,
		},
	}
	for _, tc := range tests {
		assert.Equal(tc.want, splitAndFormatMessage(tc.msg), tc.name)
	}
}

// The only tags in the output are the ones added by the formatter
func TestSplitAndFormatMessageOnlyOurTags(t *testing.T) {
	assert := assert.New(t)
	hostile := []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror=alert(1)>`,
		`Executed as user: <b>x</b>. <svg onload=alert(1)> [SQLSTATE 42000] (Error 1).<iframe src=//evil>`,
		`[SQLSTATE 42000] (<script>1</script>)`,
		`"><script>alert(1)</script>`,
		`</td></tr></table><script>alert(1)</script>`,
	}
	for _, msg := range hostile {
		got := splitAndFormatMessage(msg)
		// take out the markup the formatter adds and nothing with < or > should be left
		rest := got
		for _, tag := range []string{"<span style='font-family: monospace;'>", "<span style='color: silver;'>", "</span>", "<br>"} {
			rest = strings.ReplaceAll(rest, tag, "")
		}
		assert.NotContains(rest, "<", msg)
		assert.NotContains(rest, ">", msg)
	}
}

// Renders the way the job pages do: {{ .MessageHTML }} in an html/template
func TestMessageHTMLInTemplate(t *testing.T) {
	tmpl, err := template.New("t").Parse(`<td>{{ .MessageHTML }}</td>`)
	require.NoError(t, err)
	row := JobHistoryRow{}
	row.MessageHTML = template.HTML(splitAndFormatMessage(`x <script>alert(1)</script> y`))
	var buf bytes.Buffer
	require.NoError(t, tmpl.Execute(&buf, row))
	assert.NotContains(t, buf.String(), "<script>")
	assert.Contains(t, buf.String(), "&lt;script&gt;alert(1)&lt;/script&gt;")
}
