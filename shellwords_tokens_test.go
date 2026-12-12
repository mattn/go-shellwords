package shellwords

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// These source-kind oracles distinguish identical values with different origins.
func TestParseTokensSourceKinds(t *testing.T) {
	for _, tt := range []struct {
		line string
		want []Token
	}{
		{"cmd | x", []Token{{Value: "cmd", Operator: false}, {Value: "|", Operator: true}, {Value: "x", Operator: false}}},
		{"cmd \"|\" x", []Token{{Value: "cmd", Operator: false}, {Value: "|", Operator: false}, {Value: "x", Operator: false}}},
		{"cmd \\| x", []Token{{Value: "cmd", Operator: false}, {Value: "|", Operator: false}, {Value: "x", Operator: false}}},
		{"cmd 2>&1", []Token{{Value: "cmd", Operator: false}, {Value: "2>&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd 2 >&1", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd &>out", []Token{{Value: "cmd", Operator: false}, {Value: "&>", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd \"2\">&1", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd '2'>&1", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd 2\"\">&1", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd \"\"2>&1", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd \\2>&1", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd x2>&1", []Token{{Value: "cmd", Operator: false}, {Value: "x2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd ٢>&1", []Token{{Value: "cmd", Operator: false}, {Value: "٢", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd 0010<<-EOF", []Token{{Value: "cmd", Operator: false}, {Value: "0010<<-", Operator: true}, {Value: "EOF", Operator: false}}},
		{"cmd 2&>out", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: "&>", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd \"\"|''", []Token{{Value: "cmd", Operator: false}, {Value: "", Operator: false}, {Value: "|", Operator: true}, {Value: "", Operator: false}}},
		{"cmd 2|x", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: "|", Operator: true}, {Value: "x", Operator: false}}},
		{"cmd $FD>&1", []Token{{Value: "cmd", Operator: false}, {Value: "10", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd $OPS>out", []Token{{Value: "cmd", Operator: false}, {Value: "x>y|z", Operator: false}, {Value: ">", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd & >out", []Token{{Value: "cmd", Operator: false}, {Value: "&", Operator: true}, {Value: ">", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd 2\\\n>&1", []Token{{Value: "cmd", Operator: false}, {Value: "2>&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd 1\\\n0>out", []Token{{Value: "cmd", Operator: false}, {Value: "10>", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd &\\\n>out", []Token{{Value: "cmd", Operator: false}, {Value: "&>", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd >\\\n>out", []Token{{Value: "cmd", Operator: false}, {Value: ">>", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd 2\\\n >&1", []Token{{Value: "cmd", Operator: false}, {Value: "2", Operator: false}, {Value: ">&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd 2>&-", []Token{{Value: "cmd", Operator: false}, {Value: "2>&", Operator: true}, {Value: "-", Operator: false}}},
		{"cmd \">\"out", []Token{{Value: "cmd", Operator: false}, {Value: ">out", Operator: false}}},
		{"cmd 2\\>out", []Token{{Value: "cmd", Operator: false}, {Value: "2>out", Operator: false}}},
	} {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.ParseBacktick = false
			p.Getenv = func(k string) string { return map[string]string{"FD": "10", "OPS": "x>y|z"}[k] }
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("tokens=%#v error=%v Position=%d want=%#v", got, err, p.Position, tt.want)
			}
		})
	}
}

func TestParseTokensOperatorSet(t *testing.T) {
	for _, tt := range []struct {
		line string
		want []Token
	}{
		{"cmd<<-next", []Token{{Value: "cmd", Operator: false}, {Value: "<<-", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd&&next", []Token{{Value: "cmd", Operator: false}, {Value: "&&", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd||next", []Token{{Value: "cmd", Operator: false}, {Value: "||", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd;;next", []Token{{Value: "cmd", Operator: false}, {Value: ";;", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd;&next", []Token{{Value: "cmd", Operator: false}, {Value: ";&", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd<<next", []Token{{Value: "cmd", Operator: false}, {Value: "<<", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd>>next", []Token{{Value: "cmd", Operator: false}, {Value: ">>", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd<&next", []Token{{Value: "cmd", Operator: false}, {Value: "<&", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd>&next", []Token{{Value: "cmd", Operator: false}, {Value: ">&", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd<>next", []Token{{Value: "cmd", Operator: false}, {Value: "<>", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd>|next", []Token{{Value: "cmd", Operator: false}, {Value: ">|", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd;next", []Token{{Value: "cmd", Operator: false}, {Value: ";", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd&next", []Token{{Value: "cmd", Operator: false}, {Value: "&", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd|next", []Token{{Value: "cmd", Operator: false}, {Value: "|", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd<next", []Token{{Value: "cmd", Operator: false}, {Value: "<", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd>next", []Token{{Value: "cmd", Operator: false}, {Value: ">", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd&>next", []Token{{Value: "cmd", Operator: false}, {Value: "&>", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd<<<next", []Token{{Value: "cmd", Operator: false}, {Value: "<<", Operator: true}, {Value: "<", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd;;&next", []Token{{Value: "cmd", Operator: false}, {Value: ";;", Operator: true}, {Value: "&", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd|&next", []Token{{Value: "cmd", Operator: false}, {Value: "|", Operator: true}, {Value: "&", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd&>>next", []Token{{Value: "cmd", Operator: false}, {Value: "&>", Operator: true}, {Value: ">", Operator: true}, {Value: "next", Operator: false}}},
	} {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("%#v %v want %#v", got, err, tt.want)
			}
		})
	}
}

func TestParseTokensDescriptorExclusions(t *testing.T) {
	for _, tt := range []struct {
		line, excluded string
		want           []Token
	}{
		{"cmd 2>&1", "&", []Token{{Value: "cmd", Operator: false}, {Value: "2>", Operator: true}, {Value: "&1", Operator: false}}},
		{"cmd 2>&1", ">", []Token{{Value: "cmd", Operator: false}, {Value: "2>", Operator: false}, {Value: "&", Operator: true}, {Value: "1", Operator: false}}},
		{"cmd 10<<-EOF", "-", []Token{{Value: "cmd", Operator: false}, {Value: "10<<", Operator: true}, {Value: "-EOF", Operator: false}}},
		{"cmd &>out", ">", []Token{{Value: "cmd", Operator: false}, {Value: "&", Operator: true}, {Value: ">out", Operator: false}}},
		{"cmd &>out", "&", []Token{{Value: "cmd", Operator: false}, {Value: "&", Operator: false}, {Value: ">", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd>out|next", ">", []Token{{Value: "cmd>out", Operator: false}, {Value: "|", Operator: true}, {Value: "next", Operator: false}}},
		{"cmd>|out", "|", []Token{{Value: "cmd", Operator: false}, {Value: ">", Operator: true}, {Value: "|out", Operator: false}}},
		{"cmd>out|next", ";&|<>", []Token{{Value: "cmd>out|next", Operator: false}}},
	} {
		t.Run(tt.line+tt.excluded, func(t *testing.T) {
			p := NewParser()
			p.SetExcludeSeparators([]rune(tt.excluded)...)
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("%#v %v want %#v", got, err, tt.want)
			}
			if string(p.ExcludedSeparators()) != tt.excluded {
				t.Fatal("exclusion mutation")
			}
		})
	}
}

func TestParseTokensAssignmentPrefix(t *testing.T) {
	for _, tt := range []struct {
		line string
		envs []string
		want []Token
	}{
		{"A=1 cmd|B=2 next", []string{"A=1"}, []Token{{Value: "cmd", Operator: false}, {Value: "|", Operator: true}, {Value: "B=2", Operator: false}, {Value: "next", Operator: false}}},
		{">out A=1 cmd", []string{}, []Token{{Value: ">", Operator: true}, {Value: "out", Operator: false}, {Value: "A=1", Operator: false}, {Value: "cmd", Operator: false}}},
		{"A=1|B=$VALUE next", []string{"A=1"}, []Token{{Value: "|", Operator: true}, {Value: "B=a", Operator: false}, {Value: "b", Operator: false}, {Value: "next", Operator: false}}},
		{"A=$VALUE>out B=$VALUE", []string{"A=a b"}, []Token{{Value: ">", Operator: true}, {Value: "out", Operator: false}, {Value: "B=a", Operator: false}, {Value: "b", Operator: false}}},
		{"$EMPTY A=1 cmd", []string{}, []Token{{Value: "A=1", Operator: false}, {Value: "cmd", Operator: false}}},
		{"\"A=1\"|B=2", []string{}, []Token{{Value: "A=1", Operator: false}, {Value: "|", Operator: true}, {Value: "B=2", Operator: false}}},
		{"A=$EMPTY B=2", []string{"A=", "B=2"}, []Token{}},
	} {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.Getenv = func(k string) string { return map[string]string{"VALUE": "a b", "EMPTY": ""}[k] }
			envs, got, err := p.ParseTokensWithEnvs(tt.line)
			if err != nil || !reflect.DeepEqual(envs, tt.envs) || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("envs=%#v tokens=%#v error=%v pos=%d want %#v %#v", envs, got, err, p.Position, tt.envs, tt.want)
			}
		})
	}
}

func TestParseTokensExpansionOrigins(t *testing.T) {
	tests := []struct {
		line string
		want []Token
	}{
		{`cmd ${EMPTY}2>out`, []Token{{Value: "cmd"}, {Value: "2"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd ${SPACE}2>out`, []Token{{Value: "cmd"}, {Value: "2"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd $FD 2>out`, []Token{{Value: "cmd"}, {Value: "10"}, {Value: "2>", Operator: true}, {Value: "out"}}},
		{`cmd "$FD">out`, []Token{{Value: "cmd"}, {Value: "10"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd $SYNTAX>out`, []Token{{Value: "cmd"}, {Value: "#x|2>&1"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd $QUOTES>out`, []Token{{Value: "cmd"}, {Value: "'\"\\"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd $SPLIT>out`, []Token{{Value: "cmd"}, {Value: "1"}, {Value: "2"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd "$EMPTY">out`, []Token{{Value: "cmd"}, {Value: ""}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd ${}>out`, []Token{{Value: "cmd"}, {Value: "${}"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd "$LITERAL">out`, []Token{{Value: "cmd"}, {Value: "$(raw)|`raw`"}, {Value: ">", Operator: true}, {Value: "out"}}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.ParseComment = true
			p.Getenv = func(k string) string {
				if k == "" {
					t.Fatal("empty variable lookup")
				}
				return map[string]string{"EMPTY": "", "SPACE": " \t\n", "FD": "10", "SYNTAX": "#x|2>&1", "QUOTES": "'\"\\", "SPLIT": "1 2", "LITERAL": "$(raw)|`raw`"}[k]
			}
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("%#v %v Position=%d want %#v", got, err, p.Position, tt.want)
			}
		})
	}
}

func TestParseTokensAssignmentOrigins(t *testing.T) {
	tests := []struct {
		line string
		envs []string
		want []Token
	}{
		{`A=1 2>out B=2`, []string{"A=1"}, []Token{{Value: "2>", Operator: true}, {Value: "out"}, {Value: "B=2"}}},
		{`A=1 cmd 2>&1 B=2`, []string{"A=1"}, []Token{{Value: "cmd"}, {Value: "2>&", Operator: true}, {Value: "1"}, {Value: "B=2"}}},
		{`A="x y" B='z' cmd`, []string{"A=x y", "B=z"}, []Token{{Value: "cmd"}}},
		{`A$EMPTY=1 B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "B=2"}}},
		{`"A"=1 B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "B=2"}}},
		{`A\=1 B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "B=2"}}},
		{`A"="1 B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "B=2"}}},
		{`$ASSIGN B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "B=2"}}},
		{`${SPACE}A=1 B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "B=2"}}},
		{`A=$SPACE B=2`, []string{"A= \t\n", "B=2"}, []Token{}},
		{`A=1 $EMPTY B=$VALUE`, []string{"A=1"}, []Token{{Value: "B=a"}, {Value: "b"}}},
		{`A=${} B=$VALUE`, []string{"A=${}", "B=a b"}, []Token{}},
		{"A\\\n=1 cmd|B=2", []string{"A=1"}, []Token{{Value: "cmd"}, {Value: "|", Operator: true}, {Value: "B=2"}}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.Getenv = func(k string) string {
				if k == "" {
					t.Fatal("empty variable lookup")
				}
				return map[string]string{"VALUE": "a b", "SPACE": " \t\n", "EMPTY": "", "ASSIGN": "A=1"}[k]
			}
			envs, got, err := p.ParseTokensWithEnvs(tt.line)
			if err != nil || !reflect.DeepEqual(envs, tt.envs) || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("%#v %#v %v Position=%d want %#v %#v", envs, got, err, p.Position, tt.envs, tt.want)
			}
		})
	}
	p := NewParser()
	p.ParseEnv = true
	p.Getenv = func(string) string { return "a b" }
	got, err := p.ParseTokens("A=$VALUE")
	if err != nil || !reflect.DeepEqual(got, []Token{{Value: "A=a"}, {Value: "b"}}) {
		t.Fatalf("ParseTokens must use Parse word splitting: %#v %v", got, err)
	}
}

func TestParseTokensContinuationBoundaries(t *testing.T) {
	tests := []struct {
		line string
		want []Token
	}{
		{"cmd <\\\n<\\\n-EOF", []Token{{Value: "cmd"}, {Value: "<<-", Operator: true}, {Value: "EOF"}}},
		{"cmd &\\\n\\\n>out", []Token{{Value: "cmd"}, {Value: "&>", Operator: true}, {Value: "out"}}},
		{"cmd 2\\\n>\\\n&1", []Token{{Value: "cmd"}, {Value: "2>&", Operator: true}, {Value: "1"}}},
		{"cmd 2\\\n\\\n>out", []Token{{Value: "cmd"}, {Value: "2>", Operator: true}, {Value: "out"}}},
		{"cmd &\\\n >out", []Token{{Value: "cmd"}, {Value: "&", Operator: true}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd '2\\\n'>out", []Token{{Value: "cmd"}, {Value: "2\\\n"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd \"2\\\n\">out", []Token{{Value: "cmd"}, {Value: "2"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd $(raw>\\\ntext)|x", []Token{{Value: "cmd"}, {Value: "$(raw>\\\ntext)"}, {Value: "|", Operator: true}, {Value: "x"}}},
		{"cmd `raw>\\\ntext`|x", []Token{{Value: "cmd"}, {Value: "`raw>\\\ntext`"}, {Value: "|", Operator: true}, {Value: "x"}}},
		{"cmd $\\\n(raw)|x", []Token{{Value: "cmd"}, {Value: "$(raw)"}, {Value: "|", Operator: true}, {Value: "x"}}},
		{"cmd ${F\\\nD}>out", []Token{{Value: "cmd"}, {Value: "10"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd $\\\nFD>out", []Token{{Value: "cmd"}, {Value: "10"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd $FD\\\n2>out", []Token{{Value: "cmd"}, {Value: "12"}, {Value: ">", Operator: true}, {Value: "out"}}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.Getenv = func(k string) string { return map[string]string{"FD": "10", "FD2": "12"}[k] }
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("%#v %v Position=%d want %#v", got, err, p.Position, tt.want)
			}
		})
	}
}

func TestParseTokensOptionsErrorsAndReuse(t *testing.T) {
	for _, p := range []*Parser{NewParser(), {}} {
		p.ParseEnv = true
		p.ParseComment = true
		p.Dir = "literal-unused-directory"
		p.SetExcludeSeparators(';')
		lookup := func(k string) string { return map[string]string{"V": "x|y"}[k] }
		p.Getenv = lookup
		for i := 0; i < 2; i++ {
			got, err := p.ParseTokens(`cmd $V;literal|"#x"`)
			want := []Token{{Value: "cmd"}, {Value: "x|y;literal"}, {Value: "|", Operator: true}, {Value: "#x"}}
			if err != nil || !reflect.DeepEqual(got, want) || p.Position != -1 {
				t.Fatalf("%#v %v Position=%d", got, err, p.Position)
			}
			for _, pos := range []int{-1, 4} {
				if pos == 4 {
					_, err = p.Parse("cmd | x")
					if err != nil || p.Position != 4 {
						t.Fatalf("legacy %v pos %d", err, p.Position)
					}
				}
				for _, line := range []string{`cmd|"`, "cmd>'", "cmd|`", `cmd>$(`, `cmd>(raw)`, `cmd>)`, "cmd>out\\"} {
					tokens, err := p.ParseTokens(line)
					if err == nil || err.Error() != "invalid command line string" || tokens != nil || p.Position != pos {
						t.Fatalf("tokens %#v %v pos %d want %d", tokens, err, p.Position, pos)
					}
					envs, tokens, err := p.ParseTokensWithEnvs(line)
					if err == nil || err.Error() != "invalid command line string" || envs != nil || tokens != nil || p.Position != pos {
						t.Fatalf("envs %#v tokens %#v %v pos %d want %d", envs, tokens, err, p.Position, pos)
					}
				}
			}
			envs, tokens, err := p.ParseTokensWithEnvs("")
			if err != nil || envs == nil || tokens == nil || len(envs) != 0 || len(tokens) != 0 || p.Position != -1 {
				t.Fatalf("empty %#v %#v %v pos %d", envs, tokens, err, p.Position)
			}
			tokens, err = p.ParseTokens("")
			if err != nil || tokens == nil || len(tokens) != 0 {
				t.Fatalf("empty tokens %#v %v", tokens, err)
			}
			envs, words, err := p.ParseWithEnvs(`A=1 cmd|B=2`)
			if err != nil || !reflect.DeepEqual(envs, []string{"A=1"}) || !reflect.DeepEqual(words, []string{"cmd"}) || p.Position != 7 {
				t.Fatalf("legacy %#v %#v %v pos %d", envs, words, err, p.Position)
			}
			if !p.ParseEnv || !p.ParseComment || p.ParseBacktick || p.Dir != "literal-unused-directory" || string(p.ExcludedSeparators()) != ";" || reflect.ValueOf(p.Getenv).Pointer() != reflect.ValueOf(lookup).Pointer() {
				t.Fatal("parser configuration changed")
			}
		}
	}
}

func TestParseTokensCommentBoundaries(t *testing.T) {
	for _, tt := range []struct {
		line string
		want []Token
	}{
		{"cmd># discarded | &>\nnext", []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: "next"}}},
		{`cmd ""#literal|x`, []Token{{Value: "cmd"}, {Value: "#literal"}, {Value: "|", Operator: true}, {Value: "x"}}},
		{`cmd \#literal|x`, []Token{{Value: "cmd"}, {Value: "#literal"}, {Value: "|", Operator: true}, {Value: "x"}}},
		{`cmd '' #discarded`, []Token{{Value: "cmd"}, {Value: ""}}},
		{`cmd $EMPTY#literal|x`, []Token{{Value: "cmd"}, {Value: "#literal"}, {Value: "|", Operator: true}, {Value: "x"}}},
	} {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.ParseComment = true
			p.Getenv = func(string) string { return "" }
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("%#v %v want %#v", got, err, tt.want)
			}
		})
	}
}

func TestParseTokensCommandSubstitution(t *testing.T) {
	// Fixed synthetic commands only; enabled substitution retains Parser options.
	p := NewParser()
	p.ParseBacktick = true
	for _, line := range []string{"cmd $(printf 2)>out", "cmd `printf 2`>out"} {
		got, err := p.ParseTokens(line)
		want := []Token{{Value: "cmd"}, {Value: "2"}, {Value: ">", Operator: true}, {Value: "out"}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%#v %v want %#v", got, err, want)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = filepath.Join(cwd, "_example")
	got, err := p.ParseTokens("cmd $(pwd)|next")
	want := []Token{{Value: "cmd"}, {Value: p.Dir}, {Value: "|", Operator: true}, {Value: "next"}}
	if err != nil || !reflect.DeepEqual(got, want) || p.Dir != want[1].Value || !p.ParseBacktick {
		t.Fatalf("%#v %v want %#v", got, err, want)
	}
	envs, got, err := p.ParseTokensWithEnvs("A=$(printf x) cmd|B=2")
	if err != nil || !reflect.DeepEqual(envs, []string{"A=x"}) || !reflect.DeepEqual(got, []Token{{Value: "cmd"}, {Value: "|", Operator: true}, {Value: "B=2"}}) {
		t.Fatalf("%#v %#v %v", envs, got, err)
	}
}

func TestParseTokensEveryOperatorExclusion(t *testing.T) {
	for _, tt := range []struct {
		line, exclude string
		want          []Token
	}{
		{"cmd<<-out", "<", []Token{{Value: "cmd<<-out", Operator: false}}},
		{"cmd<<-out", "-", []Token{{Value: "cmd", Operator: false}, {Value: "<<", Operator: true}, {Value: "-out", Operator: false}}},
		{"cmd&&out", "&", []Token{{Value: "cmd&&out", Operator: false}}},
		{"cmd||out", "|", []Token{{Value: "cmd||out", Operator: false}}},
		{"cmd;;out", ";", []Token{{Value: "cmd;;out", Operator: false}}},
		{"cmd;&out", ";", []Token{{Value: "cmd;", Operator: false}, {Value: "&", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd;&out", "&", []Token{{Value: "cmd", Operator: false}, {Value: ";", Operator: true}, {Value: "&out", Operator: false}}},
		{"cmd<<out", "<", []Token{{Value: "cmd<<out", Operator: false}}},
		{"cmd>>out", ">", []Token{{Value: "cmd>>out", Operator: false}}},
		{"cmd<&out", "<", []Token{{Value: "cmd<", Operator: false}, {Value: "&", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd<&out", "&", []Token{{Value: "cmd", Operator: false}, {Value: "<", Operator: true}, {Value: "&out", Operator: false}}},
		{"cmd>&out", ">", []Token{{Value: "cmd>", Operator: false}, {Value: "&", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd>&out", "&", []Token{{Value: "cmd", Operator: false}, {Value: ">", Operator: true}, {Value: "&out", Operator: false}}},
		{"cmd<>out", "<", []Token{{Value: "cmd<", Operator: false}, {Value: ">", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd<>out", ">", []Token{{Value: "cmd", Operator: false}, {Value: "<", Operator: true}, {Value: ">out", Operator: false}}},
		{"cmd>|out", ">", []Token{{Value: "cmd>", Operator: false}, {Value: "|", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd>|out", "|", []Token{{Value: "cmd", Operator: false}, {Value: ">", Operator: true}, {Value: "|out", Operator: false}}},
		{"cmd;out", ";", []Token{{Value: "cmd;out", Operator: false}}},
		{"cmd&out", "&", []Token{{Value: "cmd&out", Operator: false}}},
		{"cmd|out", "|", []Token{{Value: "cmd|out", Operator: false}}},
		{"cmd<out", "<", []Token{{Value: "cmd<out", Operator: false}}},
		{"cmd>out", ">", []Token{{Value: "cmd>out", Operator: false}}},
		{"cmd&>out", "&", []Token{{Value: "cmd&", Operator: false}, {Value: ">", Operator: true}, {Value: "out", Operator: false}}},
		{"cmd&>out", ">", []Token{{Value: "cmd", Operator: false}, {Value: "&", Operator: true}, {Value: ">out", Operator: false}}},
	} {
		t.Run(tt.line+tt.exclude, func(t *testing.T) {
			p := NewParser()
			p.SetExcludeSeparators([]rune(tt.exclude)...)
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("%#v %v want %#v", got, err, tt.want)
			}
		})
	}
}

// Nested substitutions are one word until their outer closing parenthesis.
// Operators inside a disabled substitution remain literal source data.
func TestParseTokensNestedSubstitution(t *testing.T) {
	for _, tt := range []struct {
		line string
		want []Token
	}{
		{`cmd $(a $(b)|c) 2>&1 | "|"`, []Token{{Value: "cmd"}, {Value: "$(a $(b)|c)"}, {Value: "2>&", Operator: true}, {Value: "1"}, {Value: "|", Operator: true}, {Value: "|"}}},
		{`cmd $(a (b)) $(c (d))`, []Token{{Value: "cmd"}, {Value: "$(a (b))"}, {Value: "$(c (d))"}}},
		{`cmd $((1 + 2))>out`, []Token{{Value: "cmd"}, {Value: "$((1 + 2))"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd $(a $(b)#x)>out # ignored`, []Token{{Value: "cmd"}, {Value: "$(a $(b)#x)"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd $\\\n(a $(b)) 0010<\\\n<-EOF", []Token{{Value: "cmd"}, {Value: "$(a $(b))"}, {Value: "0010<<-", Operator: true}, {Value: "EOF"}}},
		{`cmd '$(a $(b))'2>&1`, []Token{{Value: "cmd"}, {Value: "$(a $(b))2"}, {Value: ">&", Operator: true}, {Value: "1"}}},
	} {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseBacktick = false
			p.ParseEnv = true
			p.ParseComment = true
			p.Getenv = func(string) string { t.Fatal("disabled nested body must not expand"); return "" }
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("tokens=%#v error=%v Position=%d want=%#v", got, err, p.Position, tt.want)
			}
		})
	}
	p := NewParser()
	envs, tokens, err := p.ParseTokensWithEnvs(`A=$(a $(b)) cmd 2>&1`)
	want := []Token{{Value: "cmd"}, {Value: "2>&", Operator: true}, {Value: "1"}}
	if err != nil || !reflect.DeepEqual(envs, []string{"A=$(a $(b))"}) || !reflect.DeepEqual(tokens, want) || p.Position != -1 {
		t.Fatalf("envs=%#v tokens=%#v error=%v Position=%d", envs, tokens, err, p.Position)
	}
	// A separator exclusion still takes priority after the outer close.
	p.SetExcludeSeparators('>')
	tokens, err = p.ParseTokens(`cmd $(a $(b))>out|next`)
	want = []Token{{Value: "cmd"}, {Value: "$(a $(b))>out"}, {Value: "|", Operator: true}, {Value: "next"}}
	if err != nil || !reflect.DeepEqual(tokens, want) {
		t.Fatalf("excluded: %#v %v", tokens, err)
	}
}

func TestParseTokensNestedSubstitutionEnabled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	for _, tt := range []struct {
		line string
		want []Token
	}{
		{`cmd $(printf '%s' $(printf 2))>&1`, []Token{{Value: "cmd"}, {Value: "2"}, {Value: ">&", Operator: true}, {Value: "1"}}},
		{`cmd $(printf '%s' $(printf '|'))|"|"`, []Token{{Value: "cmd"}, {Value: "|"}, {Value: "|", Operator: true}, {Value: "|"}}},
		{`cmd $(printf '%s' $(printf hello)) $(printf '%s' $(printf world))`, []Token{{Value: "cmd"}, {Value: "hello"}, {Value: "world"}}},
	} {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseBacktick = true
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("tokens=%#v error=%v Position=%d want=%#v", got, err, p.Position, tt.want)
			}
		})
	}
	p := NewParser()
	p.ParseBacktick = true
	for _, tt := range []struct {
		line string
		envs []string
		want []Token
	}{
		{`A=$(printf '%s' $(printf hello)) cmd 2>&1`, []string{"A=hello"}, []Token{{Value: "cmd"}, {Value: "2>&", Operator: true}, {Value: "1"}}},
		{`$(printf '%s' $(printf A))=1 cmd`, []string{}, []Token{{Value: "A=1"}, {Value: "cmd"}}},
		{`$(printf '%s' $(printf '')) A=1 cmd`, []string{}, []Token{{Value: "A=1"}, {Value: "cmd"}}},
	} {
		t.Run(tt.line, func(t *testing.T) {
			envs, got, err := p.ParseTokensWithEnvs(tt.line)
			if err != nil || !reflect.DeepEqual(envs, tt.envs) || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("envs=%#v tokens=%#v error=%v Position=%d", envs, got, err, p.Position)
			}
		})
	}
}

func TestParseTokensNestedErrorsAndReuse(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, line := range []string{`)`, `cmd $(printf '%s' $(printf hello)`, `cmd $(a (b)`, `cmd $(printf hello) )`} {
			p := NewParser()
			p.ParseBacktick = enabled
			p.Position = 73
			tokens, err := p.ParseTokens(line)
			if tokens != nil || err == nil || p.Position != 73 {
				t.Fatalf("ParseTokens(%q), enabled=%v: %#v %v %d", line, enabled, tokens, err, p.Position)
			}
			envs, tokens, err := p.ParseTokensWithEnvs(line)
			if envs != nil || tokens != nil || err == nil || p.Position != 73 {
				t.Fatalf("ParseTokensWithEnvs(%q): %#v %#v %v %d", line, envs, tokens, err, p.Position)
			}
			// A failed call must not leave nesting or typed mode on this parser.
			tokens, err = p.ParseTokens(`cmd 2>&1`)
			want := []Token{{Value: "cmd"}, {Value: "2>&", Operator: true}, {Value: "1"}}
			if err != nil || !reflect.DeepEqual(tokens, want) || p.Position != -1 {
				t.Fatalf("typed reuse: %#v %v %d", tokens, err, p.Position)
			}
			p.ParseBacktick = false
			args, err := p.Parse(`cmd $(a $(b)) 2>&1`)
			if err != nil || !reflect.DeepEqual(args, []string{"cmd", "$(a $(b))"}) || p.Position != 14 {
				t.Fatalf("legacy reuse: %#v %v %d", args, err, p.Position)
			}
			args, err = p.Parse(`cmd 2>&1`)
			if err != nil || !reflect.DeepEqual(args, []string{"cmd"}) || p.Position != 4 {
				t.Fatalf("legacy fd: %#v %v %d", args, err, p.Position)
			}
		}
	}
}
