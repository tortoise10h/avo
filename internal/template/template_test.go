package template

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/tortoise10h/avo/internal/store"
)

func assertSegmentInvariants(t *testing.T, res Result) {
	t.Helper()

	if res.Command == "" {
		if len(res.Segments) != 0 {
			t.Fatalf("empty command should have 0 segments, got %+v", res.Segments)
		}
		return
	}

	if len(res.Segments) == 0 {
		t.Fatalf("non-empty command %q has 0 segments", res.Command)
	}

	var rebuilt strings.Builder
	pos := 0
	for i, seg := range res.Segments {
		if seg.Text == "" {
			t.Fatalf("segment[%d] has empty Text: %+v", i, seg)
		}
		if seg.Start != pos {
			t.Fatalf("segment[%d] Start=%d, want %d (command=%q, segments=%+v)", i, seg.Start, pos, res.Command, res.Segments)
		}
		if seg.End != seg.Start+len(seg.Text) {
			t.Fatalf("segment[%d] End=%d, want %d", i, seg.End, seg.Start+len(seg.Text))
		}
		if seg.End > len(res.Command) {
			t.Fatalf("segment[%d] End=%d exceeds len(Command)=%d", i, seg.End, len(res.Command))
		}
		if got := res.Command[seg.Start:seg.End]; got != seg.Text {
			t.Fatalf("Command[%d:%d] = %q, want %q", seg.Start, seg.End, got, seg.Text)
		}
		if i > 0 && seg.Kind == SegmentLiteral && res.Segments[i-1].Kind == SegmentLiteral {
			t.Fatalf("adjacent SegmentLiteral at index %d and %d: %+v", i-1, i, res.Segments)
		}

		switch seg.Kind {
		case SegmentValue, SegmentFlag, SegmentPlaceholder:
			if seg.ParamKey == "" {
				t.Fatalf("segment[%d] (%s) must have non-empty ParamKey", i, seg.Kind)
			}
		case SegmentLiteral, SegmentSuffix:
			if seg.ParamKey != "" {
				t.Fatalf("segment[%d] (%s) must have empty ParamKey, got %q", i, seg.Kind, seg.ParamKey)
			}
		}

		rebuilt.WriteString(seg.Text)
		pos = seg.End
	}

	if pos != len(res.Command) {
		t.Fatalf("segments end at %d, want len(Command)=%d", pos, len(res.Command))
	}
	if rebuilt.String() != res.Command {
		t.Fatalf("rebuilt %q != Command %q", rebuilt.String(), res.Command)
	}
}

func assertTokenInvariants(t *testing.T, tmpl string, tokens []Token) {
	t.Helper()

	if tmpl == "" {
		if len(tokens) != 0 {
			t.Fatalf("empty template should produce 0 tokens, got %+v", tokens)
		}
		return
	}

	pos := 0
	for i, tok := range tokens {
		if tok.Start != pos {
			t.Fatalf("token[%d] Start=%d, want %d", i, tok.Start, pos)
		}
		if tok.End <= tok.Start || tok.End > len(tmpl) {
			t.Fatalf("token[%d] invalid span [%d:%d] for len %d", i, tok.Start, tok.End, len(tmpl))
		}
		if got := tmpl[tok.Start:tok.End]; got != tok.Raw {
			t.Fatalf("tmpl[%d:%d] = %q, want Raw %q", tok.Start, tok.End, got, tok.Raw)
		}
		if i > 0 && tok.Kind == TokenLiteral && tokens[i-1].Kind == TokenLiteral {
			t.Fatalf("adjacent TokenLiteral at %d and %d", i-1, i)
		}
		pos = tok.End
	}
	if pos != len(tmpl) {
		t.Fatalf("tokens end at %d, want len(tmpl)=%d", pos, len(tmpl))
	}
}

func TestParseAndEscaping(t *testing.T) {
	tests := []struct {
		name         string
		tmpl         string
		wantKeys     []string
		wantLitTexts []string // expected Token.Text for literal tokens in order
	}{
		{
			name:         "empty template",
			tmpl:         "",
			wantKeys:     nil,
			wantLitTexts: nil,
		},
		{
			name:         "plain static command",
			tmpl:         "git fetch --all -p",
			wantKeys:     nil,
			wantLitTexts: []string{"git fetch --all -p"},
		},
		{
			name:         "standard placeholders",
			tmpl:         "docker run --name {name} -p {dest_port}:{source_port} mysql:{image-tag}",
			wantKeys:     []string{"name", "dest_port", "source_port", "image-tag"},
			wantLitTexts: []string{"docker run --name ", " -p ", ":", " mysql:"},
		},
		{
			name:         "escaped placeholder unescapes backslash",
			tmpl:         `echo \{name} {name}`,
			wantKeys:     []string{"name"},
			wantLitTexts: []string{"echo {name} "},
		},
		{
			name:         "backslash before non-placeholder regex preserved",
			tmpl:         `grep -E 'a\{2,4\}' {file}`,
			wantKeys:     []string{"file"},
			wantLitTexts: []string{`grep -E 'a\{2,4\}' `},
		},
		{
			name:         "double-brace go template preserved literally",
			tmpl:         `docker ps --format '{{.Names}} {{.Status}}' {all}`,
			wantKeys:     []string{"all"},
			wantLitTexts: []string{`docker ps --format '{{.Names}} {{.Status}}' `},
		},
		{
			name:         "double-brace around valid identifier stays literal",
			tmpl:         `echo '{{name}}' {name}`,
			wantKeys:     []string{"name"},
			wantLitTexts: []string{`echo '{{name}}' `},
		},
		{
			name:         "awk braces stay literal",
			tmpl:         `awk '{print $1}' {file}`,
			wantKeys:     []string{"file"},
			wantLitTexts: []string{`awk '{print $1}' `},
		},
		{
			name:         "json with embedded placeholder and trailing double closing brace",
			tmpl:         `curl -X POST -d '{"count": {count}, "env": "{env}"}' https://api.example.com`,
			wantKeys:     []string{"count", "env"},
			wantLitTexts: []string{`curl -X POST -d '{"count": `, `, "env": "`, `"}' https://api.example.com`},
		},
		{
			name:         "json placeholder immediately before closing brace",
			tmpl:         `curl -d '{"count":{count}}'`,
			wantKeys:     []string{"count"},
			wantLitTexts: []string{`curl -d '{"count":`, `}'`},
		},
		{
			name:         "unclosed brace followed by valid placeholder",
			tmpl:         `echo {unclosed {name}`,
			wantKeys:     []string{"name"},
			wantLitTexts: []string{`echo {unclosed `},
		},
		{
			name:         "repeated placeholder",
			tmpl:         `echo {name} && docker rm -f {name}`,
			wantKeys:     []string{"name", "name"},
			wantLitTexts: []string{"echo ", " && docker rm -f "},
		},
		{
			name:         "underscore-leading placeholder key",
			tmpl:         `cmd {_internal_1}`,
			wantKeys:     []string{"_internal_1"},
			wantLitTexts: []string{"cmd "},
		},
		{
			name:         "digit-leading brace content is not a placeholder",
			tmpl:         `echo {123} {ok}`,
			wantKeys:     []string{"ok"},
			wantLitTexts: []string{"echo {123} "},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tokens := Parse(tc.tmpl)
			assertTokenInvariants(t, tc.tmpl, tokens)

			gotKeys := Placeholders(tc.tmpl)
			if !slices.Equal(gotKeys, tc.wantKeys) {
				t.Fatalf("Placeholders(%q) = %v, want %v", tc.tmpl, gotKeys, tc.wantKeys)
			}

			var gotLits []string
			for _, tok := range tokens {
				if tok.Kind == TokenLiteral {
					gotLits = append(gotLits, tok.Text)
				}
			}
			if !slices.Equal(gotLits, tc.wantLitTexts) {
				t.Fatalf("literal texts = %q, want %q", gotLits, tc.wantLitTexts)
			}
		})
	}
}

func TestEscapeLiteralRoundTrip(t *testing.T) {
	cases := []string{
		"",
		"docker ps -a",
		`curl -s -H "Authorization: Bearer ${API_TOKEN}" -X POST https://api.staging.io/v1/jobs -d '{"env":"staging"}'`,
		"echo {foo} {bar_baz} {a-1}",
		`echo \{foo} \\{bar}`,
		`docker ps --format '{{.Names}} {{.Status}}'`,
		`echo '{{name}}'`,
		`awk '{print $1}' file.txt`,
		`find . -name '*.go' -exec grep -n foo {} +`,
		"echo line1\necho ${HOME}",
	}

	for _, raw := range cases {
		escaped := EscapeLiteral(raw)
		if keys := Placeholders(escaped); len(keys) != 0 {
			t.Fatalf("Placeholders(EscapeLiteral(%q)) = %v, want empty (escaped=%q)", raw, keys, escaped)
		}

		if raw == "" {
			if escaped != "" {
				t.Fatalf("EscapeLiteral(\"\") = %q, want \"\"", escaped)
			}
			continue
		}

		cmd := store.Command{
			ID:       "test-cmd",
			Name:     "test-cmd",
			Template: escaped,
		}
		if err := cmd.Validate(); err != nil {
			t.Fatalf("Command.Validate() failed for raw=%q (escaped=%q): %v", raw, escaped, err)
		}

		res, err := RenderStrict(cmd, Input{})
		if err != nil {
			t.Fatalf("RenderStrict() failed for raw=%q: %v", raw, err)
		}
		if res.Command != raw {
			t.Fatalf("round-trip mismatch:\n raw:     %q\n escaped: %q\n got:     %q", raw, escaped, res.Command)
		}
		assertSegmentInvariants(t, res)
	}
}

func TestStoreValidationParity(t *testing.T) {
	// Verify that store.Command.Validate() and template.Parse agree on tricky templates.
	cmd := store.Command{
		ID:       "parity-check",
		Name:     "Parity Check",
		Template: `curl -d '{"count":{count}}' --header 'X-Lit: \{count}' --format '{{.Names}}' && awk '{print $1}' {file}`,
		Params: []store.Param{
			{Key: "count", Type: store.ParamTypeText, Default: store.StringDefault("5")},
			{Key: "file", Type: store.ParamTypeFile, Default: store.StringDefault("data.txt")},
		},
	}

	if err := cmd.Validate(); err != nil {
		t.Fatalf("store validation failed: %v", err)
	}

	res, err := RenderStrict(cmd, Input{})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, res)

	want := `curl -d '{"count":5}' --header 'X-Lit: {count}' --format '{{.Names}}' && awk '{print $1}' data.txt`
	if res.Command != want {
		t.Fatalf("Command = %q, want %q", res.Command, want)
	}
}

func TestRenderPlainStaticCommand(t *testing.T) {
	cmd := store.Command{
		ID:       "git-fetch",
		Name:     "Git Fetch All",
		Template: "git fetch --all -p",
	}

	res, err := RenderStrict(cmd, Input{})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, res)

	if res.Command != "git fetch --all -p" {
		t.Fatalf("Command = %q, want %q", res.Command, "git fetch --all -p")
	}
	if len(res.Segments) != 1 || res.Segments[0].Kind != SegmentLiteral {
		t.Fatalf("expected single SegmentLiteral, got %+v", res.Segments)
	}
}

func TestRenderDefaultsAndOverrides(t *testing.T) {
	cmd := store.Command{
		ID:       "mysql-docker",
		Name:     "MySQL Docker",
		Template: "docker run --name {name} -e MYSQL_ROOT_PASSWORD={password} {detached} -p {dest_port}:3306 {volume} mysql:{tag}",
		Params: []store.Param{
			{Key: "name", Type: store.ParamTypeText, Default: store.StringDefault("mysql-dev")},
			{Key: "password", Type: store.ParamTypeText, Default: store.StringDefault("secret")},
			{Key: "detached", Type: store.ParamTypeBoolean, Flag: "-d", Default: store.BoolDefault(true)},
			{Key: "dest_port", Type: store.ParamTypeCombobox, Options: []string{"3306", "3307"}, Default: store.StringDefault("3306")},
			{Key: "volume", Type: store.ParamTypeText, Optional: true, Flag: "-v", Default: store.StringDefault("mysql-vol:/var/lib/mysql")},
			{Key: "tag", Type: store.ParamTypeSelect, Options: []string{"8.4", "latest"}, Default: store.StringDefault("8.4")},
		},
	}

	if err := cmd.Validate(); err != nil {
		t.Fatalf("command invalid: %v", err)
	}

	// 1. All defaults.
	res, err := RenderStrict(cmd, Input{})
	if err != nil {
		t.Fatalf("RenderStrict(defaults) failed: %v", err)
	}
	assertSegmentInvariants(t, res)
	wantDefault := "docker run --name mysql-dev -e MYSQL_ROOT_PASSWORD=secret -d -p 3306:3306 -v mysql-vol:/var/lib/mysql mysql:8.4"
	if res.Command != wantDefault {
		t.Fatalf("defaults Command =\n  %q\nwant:\n  %q", res.Command, wantDefault)
	}

	// Verify exact segment kinds & keys for TUI highlighting.
	wantSegs := []struct {
		kind SegmentKind
		key  string
		text string
	}{
		{SegmentLiteral, "", "docker run --name "},
		{SegmentValue, "name", "mysql-dev"},
		{SegmentLiteral, "", " -e MYSQL_ROOT_PASSWORD="},
		{SegmentValue, "password", "secret"},
		{SegmentLiteral, "", " "},
		{SegmentFlag, "detached", "-d"},
		{SegmentLiteral, "", " -p "},
		{SegmentValue, "dest_port", "3306"},
		{SegmentLiteral, "", ":3306 "},
		{SegmentValue, "volume", "-v mysql-vol:/var/lib/mysql"},
		{SegmentLiteral, "", " mysql:"},
		{SegmentValue, "tag", "8.4"},
	}
	if len(res.Segments) != len(wantSegs) {
		t.Fatalf("len(Segments) = %d, want %d: %+v", len(res.Segments), len(wantSegs), res.Segments)
	}
	for i, w := range wantSegs {
		got := res.Segments[i]
		if got.Kind != w.kind || got.ParamKey != w.key || got.Text != w.text {
			t.Errorf("segment[%d] = {%s, %q, %q}, want {%s, %q, %q}",
				i, got.Kind, got.ParamKey, got.Text, w.kind, w.key, w.text)
		}
	}

	// 2. Toggle both detached and volume OFF, override values.
	input := NewInput(cmd)
	input.Values["name"] = "prod-db"
	input.Values["dest_port"] = "3307"
	input.Values["tag"] = "latest"
	input.Enabled["detached"] = false
	input.Enabled["volume"] = false

	resOff, err := RenderStrict(cmd, input)
	if err != nil {
		t.Fatalf("RenderStrict(toggled off) failed: %v", err)
	}
	assertSegmentInvariants(t, resOff)
	wantOff := "docker run --name prod-db -e MYSQL_ROOT_PASSWORD=secret -p 3307:3306 mysql:latest"
	if resOff.Command != wantOff {
		t.Fatalf("toggled-off Command =\n  %q\nwant:\n  %q", resOff.Command, wantOff)
	}

	// 3. Explicit empty string overrides non-empty default on required param.
	inputEmpty := NewInput(cmd)
	inputEmpty.Values["password"] = ""
	resMissing := Render(cmd, inputEmpty)
	assertSegmentInvariants(t, resMissing)
	if !slices.Equal(resMissing.Missing, []string{"password"}) {
		t.Fatalf("Missing = %v, want [password]", resMissing.Missing)
	}
	wantPreview := "docker run --name mysql-dev -e MYSQL_ROOT_PASSWORD={password} -d -p 3306:3306 -v mysql-vol:/var/lib/mysql mysql:8.4"
	if resMissing.Command != wantPreview {
		t.Fatalf("preview Command =\n  %q\nwant:\n  %q", resMissing.Command, wantPreview)
	}
	if _, err := RenderStrict(cmd, inputEmpty); !errors.Is(err, ErrMissingRequired) {
		t.Fatalf("expected ErrMissingRequired, got %v", err)
	}
}

func TestRenderFlagAndFormatVariants(t *testing.T) {
	cmd := store.Command{
		ID:       "ffmpeg-convert",
		Name:     "FFmpeg Convert",
		Template: "ffmpeg {overwrite} -i {input} {scale} {env} {colon} {output}",
		Params: []store.Param{
			{Key: "overwrite", Type: store.ParamTypeBoolean, Flag: "-y", Default: store.BoolDefault(false)},
			{Key: "input", Type: store.ParamTypeFile, Default: store.StringDefault("in.mov")},
			{Key: "scale", Type: store.ParamTypeText, Optional: true, Format: "-vf scale={value}", Default: store.StringDefault("1280:-1")},
			{Key: "env", Type: store.ParamTypeText, Optional: true, Flag: "--env="},
			{Key: "colon", Type: store.ParamTypeText, Optional: true, Flag: "-x:"},
			{Key: "output", Type: store.ParamTypeText, Default: store.StringDefault("out.mp4")},
		},
	}

	if err := cmd.Validate(); err != nil {
		t.Fatalf("command invalid: %v", err)
	}

	// Defaults: overwrite=false, scale=enabled ("1280:-1"), env=disabled, colon=disabled.
	res, err := RenderStrict(cmd, Input{})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, res)
	want := "ffmpeg -i in.mov -vf scale=1280:-1 out.mp4"
	if res.Command != want {
		t.Fatalf("Command = %q, want %q", res.Command, want)
	}

	// Enable overwrite, env, colon; disable scale.
	res2, err := RenderStrict(cmd, Input{
		Values: map[string]string{
			"env":   "prod",
			"colon": "fast",
		},
		Enabled: map[string]bool{
			"overwrite": true,
			"scale":     false,
			"env":       true,
			"colon":     true,
		},
	})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, res2)
	want2 := "ffmpeg -y -i in.mov --env=prod -x:fast out.mp4"
	if res2.Command != want2 {
		t.Fatalf("Command = %q, want %q", res2.Command, want2)
	}

	// Optional param enabled in UI, but value cleared to "" -> cleanly omitted (no dangling flag).
	res3, err := RenderStrict(cmd, Input{
		Values: map[string]string{
			"scale": "",
			"env":   "",
		},
		Enabled: map[string]bool{
			"scale": true,
			"env":   true,
		},
	})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, res3)
	want3 := "ffmpeg -i in.mov out.mp4"
	if res3.Command != want3 {
		t.Fatalf("Command = %q, want %q", res3.Command, want3)
	}
}

func TestRenderRequiredParamWithFlagOrFormat(t *testing.T) {
	cmd := store.Command{
		ID:       "req-flagged",
		Name:     "Required Flagged",
		Template: "mytool {target} {limit}",
		Params: []store.Param{
			{Key: "target", Type: store.ParamTypeText, Flag: "--target"},
			{Key: "limit", Type: store.ParamTypeText, Format: "--limit={value}"},
		},
	}

	// Required params ignore Enabled=false and report Missing when empty.
	res := Render(cmd, Input{
		Enabled: map[string]bool{
			"target": false,
			"limit":  false,
		},
	})
	assertSegmentInvariants(t, res)
	if res.Command != "mytool --target {target} --limit={limit}" {
		t.Fatalf("Command = %q, want %q", res.Command, "mytool --target {target} --limit={limit}")
	}
	if !slices.Equal(res.Missing, []string{"target", "limit"}) {
		t.Fatalf("Missing = %v, want [target limit]", res.Missing)
	}
	if _, err := RenderStrict(cmd, Input{}); !errors.Is(err, ErrMissingRequired) {
		t.Fatalf("expected ErrMissingRequired, got %v", err)
	}

	// Filled values render with flag/format.
	resFilled, err := RenderStrict(cmd, Input{
		Values: map[string]string{
			"target": "api",
			"limit":  "50",
		},
	})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, resFilled)
	if resFilled.Command != "mytool --target api --limit=50" {
		t.Fatalf("Command = %q, want %q", resFilled.Command, "mytool --target api --limit=50")
	}
}

func TestRenderWhitespaceCleanupEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		cmd      store.Command
		input    Input
		want     string
	}{
		{
			name: "omitted at start",
			cmd: store.Command{
				ID:       "start",
				Name:     "Start",
				Template: "{prefix} docker compose up",
				Params: []store.Param{
					{Key: "prefix", Type: store.ParamTypeText, Optional: true},
				},
			},
			want: "docker compose up",
		},
		{
			name: "multiple omitted at start",
			cmd: store.Command{
				ID:       "start-multi",
				Name:     "Start Multi",
				Template: "{a} {b} docker compose up",
				Params: []store.Param{
					{Key: "a", Type: store.ParamTypeBoolean, Flag: "-a"},
					{Key: "b", Type: store.ParamTypeBoolean, Flag: "-b"},
				},
			},
			want: "docker compose up",
		},
		{
			name: "omitted at end",
			cmd: store.Command{
				ID:       "end",
				Name:     "End",
				Template: "kubectl get pods {all}",
				Params: []store.Param{
					{Key: "all", Type: store.ParamTypeBoolean, Flag: "-A"},
				},
			},
			want: "kubectl get pods",
		},
		{
			name: "multiple omitted at end",
			cmd: store.Command{
				ID:       "end-multi",
				Name:     "End Multi",
				Template: "kubectl get pods {ns} {wide}",
				Params: []store.Param{
					{Key: "ns", Type: store.ParamTypeText, Optional: true, Flag: "-n"},
					{Key: "wide", Type: store.ParamTypeBoolean, Flag: "-o wide"},
				},
			},
			want: "kubectl get pods",
		},
		{
			name: "omitted at end with trailing spaces in template",
			cmd: store.Command{
				ID:       "end-trailing",
				Name:     "End Trailing",
				Template: "kubectl get pods {all}   ",
				Params: []store.Param{
					{Key: "all", Type: store.ParamTypeBoolean, Flag: "-A"},
				},
			},
			want: "kubectl get pods",
		},
		{
			name: "consecutive omitted in middle",
			cmd: store.Command{
				ID:       "mid-multi",
				Name:     "Mid Multi",
				Template: "docker run {a} {b} {c} nginx:alpine",
				Params: []store.Param{
					{Key: "a", Type: store.ParamTypeBoolean, Flag: "-d"},
					{Key: "b", Type: store.ParamTypeBoolean, Flag: "--rm"},
					{Key: "c", Type: store.ParamTypeText, Optional: true, Flag: "-v"},
				},
			},
			want: "docker run nginx:alpine",
		},
		{
			name: "omitted embedded without surrounding spaces",
			cmd: store.Command{
				ID:       "embedded",
				Name:     "Embedded",
				Template: "mycmd --flags=a{extra}b next",
				Params: []store.Param{
					{Key: "extra", Type: store.ParamTypeText, Optional: true},
				},
			},
			want: "mycmd --flags=ab next",
		},
		{
			name: "omitted touching left token only",
			cmd: store.Command{
				ID:       "touch-left",
				Name:     "Touch Left",
				Template: "mycmd prefix{extra} next",
				Params: []store.Param{
					{Key: "extra", Type: store.ParamTypeText, Optional: true},
				},
			},
			want: "mycmd prefix next",
		},
		{
			name: "omitted touching right token only",
			cmd: store.Command{
				ID:       "touch-right",
				Name:     "Touch Right",
				Template: "mycmd {extra}suffix",
				Params: []store.Param{
					{Key: "extra", Type: store.ParamTypeText, Optional: true},
				},
			},
			want: "mycmd suffix",
		},
		{
			name: "preserves intentional multiple spaces in quoted literal",
			cmd: store.Command{
				ID:       "quoted-spaces",
				Name:     "Quoted Spaces",
				Template: `echo "hello   world" {flag} done`,
				Params: []store.Param{
					{Key: "flag", Type: store.ParamTypeBoolean, Flag: "-n"},
				},
			},
			want: `echo "hello   world" done`,
		},
		{
			name: "only omitted placeholders renders empty string",
			cmd: store.Command{
				ID:       "all-omitted",
				Name:     "All Omitted",
				Template: "{a} {b}",
				Params: []store.Param{
					{Key: "a", Type: store.ParamTypeBoolean, Flag: "-a"},
					{Key: "b", Type: store.ParamTypeBoolean, Flag: "-b"},
				},
			},
			want: "",
		},
		{
			name: "omitted between two emitted params",
			cmd: store.Command{
				ID:       "between-emitted",
				Name:     "Between Emitted",
				Template: "cmd {a} {mid} {b}",
				Params: []store.Param{
					{Key: "a", Type: store.ParamTypeText, Default: store.StringDefault("one")},
					{Key: "mid", Type: store.ParamTypeBoolean, Flag: "--mid"},
					{Key: "b", Type: store.ParamTypeText, Default: store.StringDefault("two")},
				},
			},
			want: "cmd one two",
		},
		{
			name: "user value with trailing space is not mutated when next flag omitted",
			cmd: store.Command{
				ID:       "user-space",
				Name:     "User Space",
				Template: "cmd {msg} {flag}",
				Params: []store.Param{
					{Key: "msg", Type: store.ParamTypeText},
					{Key: "flag", Type: store.ParamTypeBoolean, Flag: "-v"},
				},
			},
			input: Input{
				Values: map[string]string{"msg": "hi "},
			},
			want: "cmd hi ",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := RenderStrict(tc.cmd, tc.input)
			if err != nil {
				t.Fatalf("RenderStrict failed: %v", err)
			}
			assertSegmentInvariants(t, res)
			if res.Command != tc.want {
				t.Fatalf("Command = %q, want %q", res.Command, tc.want)
			}
		})
	}
}

func TestRenderRepeatedPlaceholder(t *testing.T) {
	cmd := store.Command{
		ID:       "repeat",
		Name:     "Repeat",
		Template: `echo "Starting {name}" && docker start {name}`,
		Params: []store.Param{
			{Key: "name", Type: store.ParamTypeText},
		},
	}

	// Missing: deduplicated in Missing, both rendered as SegmentPlaceholder.
	resMissing := Render(cmd, Input{})
	assertSegmentInvariants(t, resMissing)
	if !slices.Equal(resMissing.Missing, []string{"name"}) {
		t.Fatalf("Missing = %v, want [name]", resMissing.Missing)
	}
	placeholderCount := 0
	for _, seg := range resMissing.Segments {
		if seg.Kind == SegmentPlaceholder && seg.ParamKey == "name" {
			placeholderCount++
		}
	}
	if placeholderCount != 2 {
		t.Fatalf("expected 2 SegmentPlaceholder for name, got %d", placeholderCount)
	}

	// Filled: both rendered as SegmentValue with ParamKey="name".
	resFilled, err := RenderStrict(cmd, Input{Values: map[string]string{"name": "redis"}})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, resFilled)
	want := `echo "Starting redis" && docker start redis`
	if resFilled.Command != want {
		t.Fatalf("Command = %q, want %q", resFilled.Command, want)
	}
}

func TestRenderUnknownPlaceholder(t *testing.T) {
	// Unvalidated command referencing undeclared {ghost}.
	cmd := store.Command{
		ID:       "bad",
		Name:     "Bad",
		Template: "echo {ghost} {ghost}",
	}

	res := Render(cmd, Input{})
	assertSegmentInvariants(t, res)
	if !slices.Equal(res.Unknown, []string{"ghost"}) {
		t.Fatalf("Unknown = %v, want [ghost]", res.Unknown)
	}
	if res.Command != "echo {ghost} {ghost}" {
		t.Fatalf("Command = %q, want %q", res.Command, "echo {ghost} {ghost}")
	}

	if _, err := RenderStrict(cmd, Input{}); !errors.Is(err, ErrUnknownPlaceholder) {
		t.Fatalf("expected ErrUnknownPlaceholder, got %v", err)
	}
}

func TestRenderSuffix(t *testing.T) {
	cmd := store.Command{
		ID:       "curl-api",
		Name:     "Curl API",
		Template: "curl -s {url}",
		Params: []store.Param{
			{Key: "url", Type: store.ParamTypeText, Default: store.StringDefault("https://api.example.com")},
		},
	}

	res, err := RenderStrict(cmd, Input{Suffix: "  | jq .  "})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, res)

	want := "curl -s https://api.example.com | jq ."
	if res.Command != want {
		t.Fatalf("Command = %q, want %q", res.Command, want)
	}
	last := res.Segments[len(res.Segments)-1]
	if last.Kind != SegmentSuffix || last.Text != "| jq ." {
		t.Fatalf("last segment = %+v, want SegmentSuffix %q", last, "| jq .")
	}

	// Suffix on empty rendered command should not emit leading space.
	emptyCmd := store.Command{
		ID:       "empty",
		Name:     "Empty",
		Template: "{flag}",
		Params: []store.Param{
			{Key: "flag", Type: store.ParamTypeBoolean, Flag: "-v"},
		},
	}
	resEmpty, err := RenderStrict(emptyCmd, Input{Suffix: "--help"})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, resEmpty)
	if resEmpty.Command != "--help" {
		t.Fatalf("Command = %q, want %q", resEmpty.Command, "--help")
	}
}

func TestRenderMultibyteUTF8Offsets(t *testing.T) {
	cmd := store.Command{
		ID:       "utf8",
		Name:     "UTF-8",
		Template: `echo "🥑 {greeting}" {flag} "日本語"`,
		Params: []store.Param{
			{Key: "greeting", Type: store.ParamTypeText, Default: store.StringDefault("héllo 世界")},
			{Key: "flag", Type: store.ParamTypeBoolean, Flag: "-n", Default: store.BoolDefault(true)},
		},
	}

	res, err := RenderStrict(cmd, Input{})
	if err != nil {
		t.Fatalf("RenderStrict failed: %v", err)
	}
	assertSegmentInvariants(t, res)

	want := `echo "🥑 héllo 世界" -n "日本語"`
	if res.Command != want {
		t.Fatalf("Command = %q, want %q", res.Command, want)
	}
}

func TestNewInput(t *testing.T) {
	cmd := store.Command{
		ID:       "init",
		Name:     "Init",
		Template: "cmd {req} {opt_with_def} {opt_empty} {bool_on} {bool_off}",
		Params: []store.Param{
			{Key: "req", Type: store.ParamTypeText, Default: store.StringDefault("abc")},
			{Key: "opt_with_def", Type: store.ParamTypeText, Optional: true, Flag: "-a", Default: store.StringDefault("1")},
			{Key: "opt_empty", Type: store.ParamTypeText, Optional: true, Flag: "-b"},
			{Key: "bool_on", Type: store.ParamTypeBoolean, Flag: "-x", Default: store.BoolDefault(true)},
			{Key: "bool_off", Type: store.ParamTypeBoolean, Flag: "-y", Default: store.BoolDefault(false)},
		},
	}

	in := NewInput(cmd)
	if in.Values["req"] != "abc" || in.Values["opt_with_def"] != "1" || in.Values["opt_empty"] != "" {
		t.Fatalf("unexpected Values: %+v", in.Values)
	}
	if _, hasBoolInValues := in.Values["bool_on"]; hasBoolInValues {
		t.Fatalf("boolean param should not be in Values: %+v", in.Values)
	}
	if _, hasReqInEnabled := in.Enabled["req"]; hasReqInEnabled {
		t.Fatalf("required param should not be in Enabled: %+v", in.Enabled)
	}
	if !in.Enabled["opt_with_def"] || in.Enabled["opt_empty"] || !in.Enabled["bool_on"] || in.Enabled["bool_off"] {
		t.Fatalf("unexpected Enabled: %+v", in.Enabled)
	}
}
