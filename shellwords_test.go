package shellwords

import (
	"errors"
	"go/build"
	"os"
	"os/exec"
	"path"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

type testcase struct {
	line     string
	expected []string
}

var testcases = []testcase{
	{``, []string{}},
	{`""`, []string{``}},
	{`''`, []string{``}},
	{`var --bar=baz`, []string{`var`, `--bar=baz`}},
	{`var --bar="baz"`, []string{`var`, `--bar=baz`}},
	{`var "--bar=baz"`, []string{`var`, `--bar=baz`}},
	{`var "--bar='baz'"`, []string{`var`, `--bar='baz'`}},
	{"var --bar=`baz`", []string{`var`, "--bar=`baz`"}},
	{`var "--bar=\"baz'"`, []string{`var`, `--bar="baz'`}},
	{`var "--bar=\'baz\'"`, []string{`var`, `--bar='baz'`}},
	{`var --bar='\'`, []string{`var`, `--bar=\`}},
	{`var "--bar baz"`, []string{`var`, `--bar baz`}},
	{`var --"bar baz"`, []string{`var`, `--bar baz`}},
	{`var  --"bar baz"`, []string{`var`, `--bar baz`}},
	{`a "b"`, []string{`a`, `b`}},
	{`a " b "`, []string{`a`, ` b `}},
	{`a "   "`, []string{`a`, `   `}},
	{`a 'b'`, []string{`a`, `b`}},
	{`a ' b '`, []string{`a`, ` b `}},
	{`a '   '`, []string{`a`, `   `}},
	{"foo bar\\  ", []string{`foo`, `bar `}},
	{`foo "" bar ''`, []string{`foo`, ``, `bar`, ``}},
	{`foo \\`, []string{`foo`, `\`}},
	{`foo \& bar`, []string{`foo`, `&`, `bar`}},
	{"foo \\\nbar", []string{`foo`, `bar`}},
	{"foo\\\nbar", []string{`foobar`}},
	{"foo \\\n", []string{`foo`}},
	{"\"foo\\\nbar\"", []string{`foobar`}},
	{"'foo\\\nbar'", []string{"foo\\\nbar"}},
	{`sh -c "printf 'Hello\tworld\n'"`, []string{`sh`, `-c`, "printf 'Hello\tworld\n'"}},
}

func TestSimple(t *testing.T) {
	for _, testcase := range testcases {
		args, err := Parse(testcase.line)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(args, testcase.expected) {
			t.Fatalf("Expected %#v for %q, but %#v:", testcase.expected, testcase.line, args)
		}
	}
}

func TestComment(t *testing.T) {
	allCases := append(testcases, []testcase{
		{"# comment", []string{}},
		{"foo not#comment", []string{"foo", "not#comment"}},
		{`foo "bar # baz" # comment`, []string{"foo", "bar # baz"}},
		{"foo \"bar # baz\" # comment\nfoo\nbar # baz",
			[]string{"foo", "bar # baz", "foo", "bar"}},
		{"echo '# list all files' # line\\ncomment\n# whole line comment\nls -al '#' # more comment",
			[]string{"echo", "# list all files", "ls", "-al", "#"}},
	}...)

	parser := NewParser()
	parser.ParseComment = true
	for _, testcase := range allCases {
		args, err := parser.Parse(testcase.line)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(args, testcase.expected) {
			t.Fatalf("Expected %#v for %q, but %#v:", testcase.expected, testcase.line, args)
		}
	}
}

func TestCommentInBacktick(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	parser := NewParser()
	parser.ParseComment = true
	parser.ParseBacktick = true
	args, err := parser.Parse("echo `# x` done")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "done"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEmptySubstitution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	parser := NewParser()
	parser.ParseBacktick = true
	args, err := parser.Parse("echo `true` done $(true) \"\"")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "done", ""}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestExcludeSeparators(t *testing.T) {
	parser := NewParser()
	parser.SetExcludeSeparators(';', '\t')
	args, err := parser.Parse("a;b c\td e; \"f;g\"")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"a;b", "c\td", "e;", "f;g"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
	if got := string(parser.ExcludedSeparators()); got != ";\t" {
		t.Fatalf("Expected %q, but %q:", ";\t", got)
	}
}

func TestError(t *testing.T) {
	_, err := Parse("foo '")
	if err == nil {
		t.Fatal("Should be an error")
	}
	_, err = Parse(`foo "`)
	if err == nil {
		t.Fatal("Should be an error")
	}

	_, err = Parse("foo `")
	if err == nil {
		t.Fatal("Should be an error")
	}
}

func TestShellRun(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	pwd, err := shellRun("pwd", "")
	if err != nil {
		t.Fatal(err)
	}

	pwd2, err := shellRun("pwd", path.Join(dir, "/_example"))
	if err != nil {
		t.Fatal(err)
	}

	if pwd == pwd2 {
		t.Fatal("`pwd` should be changed")
	}
}

func TestShellRunNoEnv(t *testing.T) {
	old := os.Getenv("SHELL")
	defer os.Setenv("SHELL", old)
	os.Unsetenv("SHELL")

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	pwd, err := shellRun("pwd", "")
	if err != nil {
		t.Fatal(err)
	}

	pwd2, err := shellRun("pwd", path.Join(dir, "/_example"))
	if err != nil {
		t.Fatal(err)
	}

	if pwd == pwd2 {
		t.Fatal("`pwd` should be changed")
	}
}

func TestBacktick(t *testing.T) {
	goversion, err := shellRun("go version", "")
	if err != nil {
		t.Fatal(err)
	}

	parser := NewParser()
	parser.ParseBacktick = true
	args, err := parser.Parse("echo `go version`")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", goversion}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse(`echo $(echo foo)`)
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", "foo"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse(`echo bar=$(echo 200)cm`)
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", "bar=200cm"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	parser.ParseBacktick = false
	args, err = parser.Parse(`echo $(echo "foo")`)
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", `$(echo "foo")`}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
	args, err = parser.Parse("echo $(`echo1)")
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", "$(`echo1)"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestBacktickQuoted(t *testing.T) {
	parser := NewParser()

	args, err := parser.Parse("echo `echo \"foo  bar\"`")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "`echo \"foo  bar\"`"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	if runtime.GOOS == "windows" {
		t.Skip("cmd.exe does not strip quotes")
	}

	parser.ParseBacktick = true
	args, err = parser.Parse("echo `echo \"foo  bar\"`")
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", "foo  bar"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse("echo `echo 'foo  bar'`")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestBacktickAfterQuoted(t *testing.T) {
	parser := NewParser()
	parser.ParseBacktick = true

	args, err := parser.Parse(`echo "a b" c$(echo x)d`)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "a b", "cxd"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse(`echo "a b" $(echo x)`)
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", "a b", "x"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestSubstitutionEscaped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cmd.exe does not interpret backslash escapes")
	}
	parser := NewParser()
	parser.ParseBacktick = true

	args, err := parser.Parse(`echo $(echo a\ b)`)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "a b"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse("echo `echo a\\  b`")
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", "a  b"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestBacktickMulti(t *testing.T) {
	parser := NewParser()
	parser.ParseBacktick = true
	args, err := parser.Parse(`echo $(go env GOPATH && go env GOROOT)`)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", build.Default.GOPATH + "\n" + build.Default.GOROOT}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestBacktickError(t *testing.T) {
	parser := NewParser()
	parser.ParseBacktick = true
	_, err := parser.Parse("echo `go Version`")
	if err == nil {
		t.Fatal("Should be an error")
	}
	var eerr *exec.ExitError
	if !errors.As(err, &eerr) {
		t.Fatal("Should be able to unwrap to *exec.ExitError")
	}
	_, err = parser.Parse(`echo $(echo1)`)
	if err == nil {
		t.Fatal("Should be an error")
	}
	_, err = parser.Parse(`echo FOO=$(echo1)`)
	if err == nil {
		t.Fatal("Should be an error")
	}
	_, err = parser.Parse(`echo $(echo1`)
	if err == nil {
		t.Fatal("Should be an error")
	}
	_, err = parser.Parse(`echo $ (echo1`)
	if err == nil {
		t.Fatal("Should be an error")
	}
	_, err = parser.Parse(`echo (echo1`)
	if err == nil {
		t.Fatal("Should be an error")
	}
	_, err = parser.Parse(`echo )echo1`)
	if err == nil {
		t.Fatal("Should be an error")
	}
}

func TestEnv(t *testing.T) {
	os.Setenv("FOO", "bar")

	parser := NewParser()
	parser.ParseEnv = true
	args, err := parser.Parse("echo $FOO")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "bar"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestCustomEnv(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.Getenv = func(k string) string { return map[string]string{"FOO": "baz"}[k] }
	args, err := parser.Parse("echo $FOO")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "baz"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEnvMultibyte(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.Getenv = func(k string) string { return map[string]string{"FOO": "bar"}[k] }
	args, err := parser.Parse("echo あい$FOO ${FOO}う")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "あいbar", "barう"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEnvNameEndsAtNonASCII(t *testing.T) {
	// A shell variable name is made of ASCII letters, digits and '_' only,
	// so a non-ASCII letter or digit right after $FOO is not part of the name.
	vars := map[string]string{"FOO": "bar"}
	for _, tt := range []struct {
		line     string
		expected []string
	}{
		{"echo $FOOさん", []string{"echo", "barさん"}},
		{"echo $FOOé", []string{"echo", "baré"}},
		{"echo \"$FOOé\"", []string{"echo", "baré"}},
		{"echo $FOO١", []string{"echo", "bar١"}},
		{"echo $éFOO", []string{"echo", "$éFOO"}},
		{"echo ${FOOé}", []string{"echo", "${FOOé}"}},
	} {
		parser := NewParser()
		parser.ParseEnv = true
		parser.Getenv = func(k string) string { return vars[k] }
		args, err := parser.Parse(tt.line)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.line, err)
			continue
		}
		if !reflect.DeepEqual(args, tt.expected) {
			t.Errorf("Parse(%q): expected %#v, but %#v", tt.line, tt.expected, args)
		}
	}
}

func TestEnvBareDollar(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.Getenv = func(k string) string { return map[string]string{"FOO": "bar"}[k] }
	args, err := parser.Parse("echo $@x $FOO")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "$@x", "bar"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEnvEmptyBracedName(t *testing.T) {
	tests := []struct {
		line string
		want []string
	}{
		{`echo ${} $FOO`, []string{"echo", "${}", "bar"}},
		{`a${}b`, []string{"a${}b"}},
		{`"${}"`, []string{"${}"}},
		{`"a ${} b"`, []string{"a ${} b"}},
		{`${}${FOO}`, []string{"${}bar"}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			parser := NewParser()
			parser.ParseEnv = true
			parser.Getenv = func(key string) string {
				switch key {
				case "":
					t.Errorf("Getenv called with an empty name")
				case "FOO":
					return "bar"
				}
				return ""
			}
			args, err := parser.Parse(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(args, tt.want) {
				t.Fatalf("Expected %#v, but %#v", tt.want, args)
			}
		})
	}
}

func TestEnvDigitName(t *testing.T) {
	// A name can't start with a digit, so $1abc is $1 followed by "abc",
	// as in sh. ${10} is still read whole.
	vars := map[string]string{"1": "one", "10": "ten", "1abc": "bad", "a1": "a-one"}
	for _, tt := range []struct {
		line     string
		expected []string
	}{
		{"echo $1abc", []string{"echo", "oneabc"}},
		{"echo \"$1abc\"", []string{"echo", "oneabc"}},
		{"echo $10", []string{"echo", "one0"}},
		{"echo ${10}", []string{"echo", "ten"}},
		{"echo ${1abc}", []string{"echo", "${1abc}"}},
		{"echo $a1", []string{"echo", "a-one"}},
	} {
		parser := NewParser()
		parser.ParseEnv = true
		parser.Getenv = func(k string) string { return vars[k] }
		args, err := parser.Parse(tt.line)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.line, err)
			continue
		}
		if !reflect.DeepEqual(args, tt.expected) {
			t.Errorf("Parse(%q): expected %#v, but %#v", tt.line, tt.expected, args)
		}
	}
}

func TestParseWithEnvsEmptyBracedName(t *testing.T) {
	tests := []struct {
		line               string
		wantEnvs, wantArgs []string
	}{
		{`A=${} cmd`, []string{"A=${}"}, []string{"cmd"}},
		{`A=${FOO} cmd`, []string{"A=bar baz"}, []string{"cmd"}},
		{`${}A=1 cmd`, []string{}, []string{"${}A=1", "cmd"}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			parser := NewParser()
			parser.ParseEnv = true
			parser.Getenv = func(key string) string {
				switch key {
				case "":
					t.Errorf("Getenv called with an empty name")
				case "FOO":
					return "bar baz"
				}
				return ""
			}
			envs, args, err := parser.ParseWithEnvs(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(envs, tt.wantEnvs) {
				t.Errorf("Expected %#v, but %#v", tt.wantEnvs, envs)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected %#v, but %#v", tt.wantArgs, args)
			}
		})
	}
}

func TestEnvEscapedDollar(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.Getenv = func(k string) string { return map[string]string{"FOO": "bar"}[k] }
	args, err := parser.Parse(`echo \$FOO "\$FOO" $FOO`)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "$FOO", "$FOO", "bar"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEnvQuoteBoundaries(t *testing.T) {
	tests := []struct {
		line  string
		value string
		want  []string
	}{
		{`'$FOO'`, "bar", []string{"$FOO"}},
		{`'${FOO}'`, "bar", []string{"${FOO}"}},
		{`'a\b'`, "bar", []string{`a\b`}},
		{`$FOO"x"`, "bar", []string{"barx"}},
		{`"$FOO"x`, "bar", []string{"barx"}},
		{`$FOO'x'`, "bar", []string{"barx"}},
		{`'$FOO'"$FOO"`, "bar", []string{"$FOObar"}},
		{`"'$FOO'"`, "bar", []string{"'bar'"}},
		{`$FOO"x"`, "bar baz", []string{"bar", "bazx"}},
		{`"$FOO"x`, "bar baz", []string{"bar bazx"}},
		{`'a b'$FOO`, "bar baz", []string{"a bbar", "baz"}},
		{`"a"$FOO`, " bar ", []string{"a", "bar"}},
		{`$FOO"x"`, " bar ", []string{"bar", "x"}},
		{`"a"$FOO"b"`, " ", []string{"a", "b"}},
		{`"$FOO"x`, `a"b\c`, []string{`a"b\cx`}},
		{`"$FOO"x`, "", []string{"x"}},
		{`$FOO""`, "", []string{""}},
		{`'$FOO' $FOO`, "bar", []string{"$FOO", "bar"}},
		{`a\ b"c"`, "", []string{"a bc"}},
		{`\"x"y"`, "", []string{`"xy`}},
		{`$FOO"x"`, `a"b`, []string{`a"bx`}},
		{`$FOO"x"`, `a'b`, []string{`a'bx`}},
		{`$FOO"x"`, `a\b`, []string{`a\bx`}},
		{`$FOO"x"`, `a;b`, []string{`a;bx`}},
		{`a\ b`, "", []string{"a b"}},
		{`$FOO\ x`, "bar baz", []string{"bar", "baz x"}},
		{`\$FOO"x"`, "bar", []string{"$FOOx"}},
		{`$FOO"x"`, "a\tb\rc\nd", []string{"a", "b", "c", "dx"}},
		{`\\$FOO`, "bar", []string{`\bar`}},
		{`"a\\$FOO"`, "bar", []string{`a\bar`}},
		{`""$FOO`, " bar", []string{"", "bar"}},
		{`$FOO$FOO`, "a b", []string{"a", "ba", "b"}},
		{`${FOO}x${FOO}`, " ", []string{"x"}},
		{`"${FOO}"x`, "a b", []string{"a bx"}},
		{`${FOO`, "bar", []string{"${FOO"}},
		{`"${FOO"x`, "bar", []string{"${FOOx"}},
		{`${FOO-x}`, "bar", []string{"${FOO-x}"}},
		{`'$FOO'x`, "bar", []string{"$FOOx"}},
		{`x'$FOO'`, "bar", []string{"x$FOO"}},
		{`'${FOO}'"${FOO}"`, "bar", []string{"${FOO}bar"}},
		{`"$FOO"'$FOO'`, "bar", []string{"bar$FOO"}},
		{`"a'$FOO'b"`, "bar", []string{"a'bar'b"}},
		{`'"$FOO"'`, "bar", []string{`"$FOO"`}},
		{`${FOO}"x"`, "bar", []string{"barx"}},
		{`"x"${FOO}`, "bar", []string{"xbar"}},
		{`あ$FOO"い"`, "bar", []string{"あbarい"}},
		{`$FOO'x'$FOO`, "a b", []string{"a", "bxa", "b"}},
		{`"$FOO""$FOO"`, "a b", []string{"a ba b"}},
		{`a\ b'c'`, "", []string{"a bc"}},
		{`\'x'y'`, "", []string{"'xy"}},
		{`a\\'b'`, "", []string{`a\b`}},
		{`\$FOO'x'`, "bar", []string{"$FOOx"}},
		{`\${FOO}`, "bar", []string{"${FOO}"}},
		{`"\${FOO}"`, "bar", []string{"${FOO}"}},
		{`\\\$FOO`, "bar", []string{`\$FOO`}},
		{`$FOO'x'`, `a"b`, []string{`a"bx`}},
		{`"$FOO"`, `a'b"c\d$e`, []string{`a'b"c\d$e`}},
		{`$FOO`, `\$X`, []string{`\$X`}},
		{`"$FOO"`, "$FOO", []string{"$FOO"}},
		{`$FOO`, "${FOO}", []string{"${FOO}"}},
		{`$FOO x`, "a;b", []string{"a;b", "x"}},
		{`$FOO x`, "a|b&c<d>e", []string{"a|b&c<d>e", "x"}},
		{`$FOO`, `a\tb`, []string{`a\tb`}},
		{`$FOO`, "a\xff b\uFFFD", []string{"a\xff", "b\uFFFD"}},
	}
	for _, tt := range tests {
		t.Run(tt.line+"/"+tt.value, func(t *testing.T) {
			parser := NewParser()
			parser.ParseEnv = true
			parser.Getenv = func(key string) string {
				if key == "FOO" {
					return tt.value
				}
				return ""
			}
			args, err := parser.Parse(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(args, tt.want) {
				t.Fatalf("Expected %#v, but %#v", tt.want, args)
			}
		})
	}
}

func TestEnvSplitDoesNotStartComment(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.ParseComment = true
	parser.Getenv = func(key string) string { return "a " }
	tests := []struct {
		line  string
		value string
		want  []string
	}{
		{"$FOO#x y # z", "a ", []string{"a", "#x", "y"}},
		{"${FOO}#x", "a ", []string{"a", "#x"}},
		{"$FOO#x", "", []string{"#x"}},
		{`"$FOO"#x`, "a ", []string{"a #x"}},
		{"$FOO #x", "a ", []string{"a"}},
		{"$FOO #x", "", []string{}},
		{"x $FOO\n# y\nz", "a", []string{"x", "a", "z"}},
	}
	for _, tt := range tests {
		parser.Getenv = func(string) string { return tt.value }
		args, err := parser.Parse(tt.line)
		if err != nil {
			t.Fatalf("Parse(%q) with FOO=%q: %v", tt.line, tt.value, err)
		}
		if !reflect.DeepEqual(args, tt.want) {
			t.Fatalf("Parse(%q) with FOO=%q: expected %#v, but %#v", tt.line, tt.value, tt.want, args)
		}
	}
}

func TestEnvSeparatorPosition(t *testing.T) {
	tests := []struct {
		line  string
		value string
		want  []string
		pos   int
	}{
		{"$FOO; b", "a b", []string{"a", "b"}, 4},
		{`$FOO"x"; b`, "a b", []string{"a", "bx"}, 7},
		{"${FOO}x| b", "あ い", []string{"あ", "いx"}, 7},
		{"$FOO b", "a;c", []string{"a;c", "b"}, -1},
		{"$FOO>f", "2", []string{"2"}, 4},
		{"${FOO}2>f", "a ", []string{"a", "2"}, 7},
		{"$FOO 2>f", "a", []string{"a"}, 5},
	}
	for _, tt := range tests {
		parser := NewParser()
		parser.ParseEnv = true
		parser.Getenv = func(string) string { return tt.value }
		args, err := parser.Parse(tt.line)
		if err != nil {
			t.Fatalf("Parse(%q) with FOO=%q: %v", tt.line, tt.value, err)
		}
		if !reflect.DeepEqual(args, tt.want) {
			t.Fatalf("Parse(%q) with FOO=%q: expected %#v, but %#v", tt.line, tt.value, tt.want, args)
		}
		if parser.Position != tt.pos {
			t.Fatalf("Parse(%q) with FOO=%q: expected position %d, but %d", tt.line, tt.value, tt.pos, parser.Position)
		}
	}
}

func TestQuotedDollarDoesNotStartSubstitution(t *testing.T) {
	for _, env := range []bool{false, true} {
		parser := NewParser()
		parser.ParseEnv = env
		parser.ParseBacktick = true
		for _, line := range []string{
			`\$(echo x)`, `'$'(echo x)`, `"$"(echo x)`,
			`a\$(echo x)`, `a'$'(echo x)`, `"a$"(echo x)`, `\\\$(echo x)`, `$ (echo x)`,
		} {
			args, err := parser.Parse(line)
			if err == nil {
				t.Fatalf("Parse(%q) with ParseEnv=%v: expected an error, but %#v", line, env, args)
			}
		}
	}
}

func TestEnvValueNotSubstituted(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.ParseBacktick = true
	for _, value := range []string{"$(echo x)", "`echo x`", "a$(echo x)b"} {
		for _, line := range []string{`$FOO`, `"$FOO"`, `$FOO""`} {
			parser.Getenv = func(string) string { return value }
			args, err := parser.Parse(line)
			if err != nil {
				t.Fatalf("Parse(%q) with FOO=%q: %v", line, value, err)
			}
			var want []string
			if line == `"$FOO"` {
				want = []string{value}
			} else {
				want = strings.Fields(value)
			}
			if !reflect.DeepEqual(args, want) {
				t.Fatalf("Parse(%q) with FOO=%q: expected %#v, but %#v", line, value, want, args)
			}
		}
	}
}

func TestEnvQuoteBoundariesExcludedSeparators(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.SetExcludeSeparators(';', '\t')
	parser.Getenv = func(key string) string { return "a\tb;c" }
	for _, line := range []string{"a\tb;c\"x\"", `$FOO"x"`} {
		args, err := parser.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"a\tb;cx"}
		if !reflect.DeepEqual(args, want) {
			t.Fatalf("Parse(%q): expected %#v, but %#v", line, want, args)
		}
	}

	parser.Getenv = func(key string) string { return "a\tb c\nd" }
	for _, line := range []string{`$FOO`, `${FOO}`, `$FOO""`} {
		args, err := parser.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"a\tb", "c", "d"}
		if !reflect.DeepEqual(args, want) {
			t.Fatalf("Parse(%q): expected %#v, but %#v", line, want, args)
		}
	}
}

func TestNoEnv(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	args, err := parser.Parse("echo $BAR")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEnvArguments(t *testing.T) {
	os.Setenv("FOO", "bar baz")

	parser := NewParser()
	parser.ParseEnv = true
	args, err := parser.Parse("echo $FOO")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "bar", "baz"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEnvArgumentsNotReparsed(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true
	parser.ParseBacktick = true

	tests := []struct {
		line  string
		value string
		want  []string
	}{
		{"echo $FOO", "bar '", []string{"echo", "bar", "'"}},
		{"$FOO ", "bar `", []string{"bar", "`"}},
		{"$FOO", `"a b"`, []string{`"a`, `b"`}},
		{"$FOO", "$(echo PWNED)", []string{"$(echo", "PWNED)"}},
		{"$FOO", "a;b|c>d", []string{"a;b|c>d"}},
	}
	for _, tt := range tests {
		parser.Getenv = func(string) string { return tt.value }
		args, err := parser.Parse(tt.line)
		if err != nil {
			t.Fatalf("Parse(%q) with FOO=%q: %v", tt.line, tt.value, err)
		}
		if !reflect.DeepEqual(args, tt.want) {
			t.Fatalf("Parse(%q) with FOO=%q: expected %#v, but %#v", tt.line, tt.value, tt.want, args)
		}
	}
}

func TestDupEnv(t *testing.T) {
	os.Setenv("FOO", "bar")
	os.Setenv("FOO_BAR", "baz")

	parser := NewParser()
	parser.ParseEnv = true
	args, err := parser.Parse("echo $FOO$")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "bar$"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse("echo ${FOO_BAR}$")
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"echo", "baz$"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestHaveMore(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true

	line := "echo 🍺; seq 1 10"
	args, err := parser.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"echo", "🍺"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	if parser.Position == 0 {
		t.Fatalf("Commands should be remaining")
	}

	line = string([]rune(line)[parser.Position+1:])
	args, err = parser.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"seq", "1", "10"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	if parser.Position > 0 {
		t.Fatalf("Commands should not be remaining")
	}
}

func TestHaveRedirect(t *testing.T) {
	parser := NewParser()
	parser.ParseEnv = true

	line := "ls -la 2>foo"
	args, err := parser.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"ls", "-la"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	if parser.Position == 0 {
		t.Fatalf("Commands should be remaining")
	}
}

func TestHaveRedirectPrefix(t *testing.T) {
	parser := NewParser()

	line := "cmd 2x> file"
	args, err := parser.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"cmd", "2x"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
	if rest := line[parser.Position:]; rest != "> file" {
		t.Fatalf("Expected %q, but %q:", "> file", rest)
	}

	line = "cmd 10> file"
	args, err = parser.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	expected = []string{"cmd"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
	if rest := line[parser.Position:]; rest != "10> file" {
		t.Fatalf("Expected %q, but %q:", "10> file", rest)
	}
}

func TestHaveInputRedirectPrefix(t *testing.T) {
	tests := []struct {
		line     string
		wantArgs []string
		wantRest string
	}{
		{`cmd 0<file`, []string{"cmd"}, "0<file"},
		{`cmd 10<file`, []string{"cmd"}, "10<file"},
		{`cmd 10<<EOF`, []string{"cmd"}, "10<<EOF"},
		{`cmd 10<<-EOF`, []string{"cmd"}, "10<<-EOF"},
		{`cmd 10<&0`, []string{"cmd"}, "10<&0"},
		{`cmd 10<>file`, []string{"cmd"}, "10<>file"},
		{`cmd 2x<file`, []string{"cmd", "2x"}, "<file"},
		{`cmd 10 <file`, []string{"cmd", "10"}, "<file"},
		{`cmd "10"<file`, []string{"cmd", "10"}, "<file"},
		{`cmd '10'<file`, []string{"cmd", "10"}, "<file"},
		{`cmd 1\0<file`, []string{"cmd", "10"}, "<file"},
		{`cmd 2""<file`, []string{"cmd", "2"}, "<file"},
		{`cmd $FD<file`, []string{"cmd", "10"}, "<file"},
		{`cmd $FD 2<file`, []string{"cmd", "10"}, "2<file"},
		{`cmd "x" 2<file`, []string{"cmd", "x"}, "2<file"},
		{`cmd 🍺 10<file`, []string{"cmd", "🍺"}, "10<file"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			parser := NewParser()
			parser.ParseEnv = true
			parser.Getenv = func(string) string { return "10" }
			args, err := parser.Parse(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected %#v, but %#v", tt.wantArgs, args)
			}
			if parser.Position < 0 {
				t.Fatalf("Expected a redirect position, but %d", parser.Position)
			}
			if rest := string([]rune(tt.line)[parser.Position:]); rest != tt.wantRest {
				t.Errorf("Expected %q, but %q", tt.wantRest, rest)
			}
		})
	}
}

func TestHaveQuotedRedirectPrefix(t *testing.T) {
	tests := []struct {
		line         string
		parseComment bool
		wantArgs     []string
		wantRest     string
	}{
		{
			line:     `cmd "10">file`,
			wantArgs: []string{"cmd", "10"},
			wantRest: ">file",
		},
		{
			line:     `cmd '10'>file`,
			wantArgs: []string{"cmd", "10"},
			wantRest: ">file",
		},
		{
			line:     `cmd 1\0>file`,
			wantArgs: []string{"cmd", "10"},
			wantRest: ">file",
		},
		{
			line:     `cmd 2"">file`,
			wantArgs: []string{"cmd", "2"},
			wantRest: ">file",
		},
		{
			line:     `cmd ""2>file`,
			wantArgs: []string{"cmd", "2"},
			wantRest: ">file",
		},
		{
			// Quoting earlier in the line must not disarm a later descriptor.
			line:     `cmd "x" 2>file`,
			wantArgs: []string{"cmd", "x"},
			wantRest: "2>file",
		},
		{
			// Since #77 a '#' after empty quotes is word content, not a comment
			// start, so this yields the "#comment" argument. It still exercises
			// the token boundary: tokenQuoted must be cleared before the 2> on
			// the next line, or that descriptor would be misread as quoted.
			line:         "cmd \"\"#comment\n2>file",
			parseComment: true,
			wantArgs:     []string{"cmd", "#comment"},
			wantRest:     "2>file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			parser := NewParser()
			parser.ParseComment = tt.parseComment
			args, err := parser.Parse(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected %#v, but %#v", tt.wantArgs, args)
			}
			if rest := tt.line[parser.Position:]; rest != tt.wantRest {
				t.Errorf("Expected %q, but %q", tt.wantRest, rest)
			}
		})
	}
}

func TestHaveSubstitutedRedirectPrefix(t *testing.T) {
	tests := []struct {
		line     string
		wantArgs []string
		wantRest string
	}{
		{
			line:     "cmd $(printf 2)>file",
			wantArgs: []string{"cmd", "2"},
			wantRest: ">file",
		},
		{
			line:     "cmd `printf 2`>file",
			wantArgs: []string{"cmd", "2"},
			wantRest: ">file",
		},
		{
			// Output longer than the line must not rewind Position below zero.
			line:     "cmd $(printf %040d 0)>file",
			wantArgs: []string{"cmd", strings.Repeat("0", 40)},
			wantRest: ">file",
		},
		{
			// A substitution earlier in the line must not disarm a later descriptor.
			line:     "cmd $(printf x) 2>file",
			wantArgs: []string{"cmd", "x"},
			wantRest: "2>file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			parser := NewParser()
			parser.ParseBacktick = true
			args, err := parser.Parse(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected %#v, but %#v", tt.wantArgs, args)
			}
			if parser.Position < 0 || parser.Position > len(tt.line) {
				t.Fatalf("Position out of range: %d", parser.Position)
			}
			if rest := tt.line[parser.Position:]; rest != tt.wantRest {
				t.Errorf("Expected %q, but %q", tt.wantRest, rest)
			}
		})
	}
}

func TestBackquoteInFlag(t *testing.T) {
	parser := NewParser()
	parser.ParseBacktick = true
	args, err := parser.Parse("cmd -flag=`echo val1` -flag=val2")
	if err != nil {
		panic(err)
	}
	expected := []string{"cmd", "-flag=val1", "-flag=val2"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestEnvInQuoted(t *testing.T) {
	os.Setenv("FOO", "bar")

	parser := NewParser()
	parser.ParseEnv = true
	args, err := parser.Parse(`ssh 127.0.0.1 "echo $FOO"`)
	if err != nil {
		panic(err)
	}
	expected := []string{"ssh", "127.0.0.1", "echo bar"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse(`ssh 127.0.0.1 "echo \$FOO"`)
	if err != nil {
		panic(err)
	}
	expected = []string{"ssh", "127.0.0.1", "echo $FOO"}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	args, err = parser.Parse(`ssh 127.0.0.1 "echo \\$FOO"`)
	if err != nil {
		panic(err)
	}
	expected = []string{"ssh", "127.0.0.1", `echo \bar`}
	if !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestParseWithEnvs(t *testing.T) {
	tests := []struct {
		line               string
		wantEnvs, wantArgs []string
	}{
		{
			line:     "FOO=foo cmd --args=A=B",
			wantEnvs: []string{"FOO=foo"},
			wantArgs: []string{"cmd", "--args=A=B"},
		},
		{
			line:     "FOO=foo BAR=bar cmd --args=A=B -A=B",
			wantEnvs: []string{"FOO=foo", "BAR=bar"},
			wantArgs: []string{"cmd", "--args=A=B", "-A=B"},
		},
		{
			line:     `sh -c "FOO=foo BAR=bar cmd --args=A=B -A=B"`,
			wantEnvs: []string{},
			wantArgs: []string{"sh", "-c", "FOO=foo BAR=bar cmd --args=A=B -A=B"},
		},
		{
			line:     "cmd --args=A=B -A=B",
			wantEnvs: []string{},
			wantArgs: []string{"cmd", "--args=A=B", "-A=B"},
		},
		{
			line:     "FOO=a=b cmd",
			wantEnvs: []string{"FOO=a=b"},
			wantArgs: []string{"cmd"},
		},
		{
			line:     "LS_COLORS=di=34:ln=35 ls",
			wantEnvs: []string{"LS_COLORS=di=34:ln=35"},
			wantArgs: []string{"ls"},
		},
		{
			line:     "=x 1a=b cmd",
			wantEnvs: []string{},
			wantArgs: []string{"=x", "1a=b", "cmd"},
		},
		// Quoting or escaping the name or the '=' makes the word an
		// ordinary argument, like in sh: "A=1" runs a command named A=1.
		{
			line:     `"FOO=foo" cmd`,
			wantEnvs: []string{},
			wantArgs: []string{"FOO=foo", "cmd"},
		},
		{
			line:     `'FOO=foo' cmd`,
			wantEnvs: []string{},
			wantArgs: []string{"FOO=foo", "cmd"},
		},
		{
			line:     `FOO\=foo cmd`,
			wantEnvs: []string{},
			wantArgs: []string{"FOO=foo", "cmd"},
		},
		{
			line:     `F"OO"=foo cmd`,
			wantEnvs: []string{},
			wantArgs: []string{"FOO=foo", "cmd"},
		},
		{
			line:     `FOO"="foo cmd`,
			wantEnvs: []string{},
			wantArgs: []string{"FOO=foo", "cmd"},
		},
		{
			line:     `FOO=foo "BAR=bar" cmd`,
			wantEnvs: []string{"FOO=foo"},
			wantArgs: []string{"BAR=bar", "cmd"},
		},
		// Quoting the value is fine.
		{
			line:     `FOO="foo bar" BAR='a b' BAZ=\$x cmd`,
			wantEnvs: []string{"FOO=foo bar", "BAR=a b", "BAZ=$x"},
			wantArgs: []string{"cmd"},
		},
		{
			line:     `FOO= BAR="" cmd`,
			wantEnvs: []string{"FOO=", "BAR="},
			wantArgs: []string{"cmd"},
		},
		// A backslash-newline is removed before words are split, so it
		// does not quote anything.
		{
			line:     "FOO=foo \\\nBAR=bar \\\ncmd",
			wantEnvs: []string{"FOO=foo", "BAR=bar"},
			wantArgs: []string{"cmd"},
		},
		{
			line:     "FO\\\nO=foo cmd",
			wantEnvs: []string{"FOO=foo"},
			wantArgs: []string{"cmd"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			envs, args, err := ParseWithEnvs(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(envs, tt.wantEnvs) {
				t.Errorf("Expected %#v, but %#v", tt.wantEnvs, envs)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected %#v, but %#v", tt.wantArgs, args)
			}
		})
	}
}

func TestParseWithEnvsExpansion(t *testing.T) {
	env := map[string]string{"ASSIGN": "FOO=foo", "TWO": "FOO=foo BAR=bar", "EMPTY": "", "ONE": "x", "VAL": "x y", "SP": " ", "SPLIT": "a BAR=bar"}
	tests := []struct {
		line               string
		wantEnvs, wantArgs []string
	}{
		// The result of an expansion is never an assignment.
		{"$ASSIGN cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{`"$ASSIGN" cmd`, []string{}, []string{"FOO=foo", "cmd"}},
		{"$TWO cmd", []string{}, []string{"FOO=foo", "BAR=bar", "cmd"}},
		{"${EMPTY}FOO=foo cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"FOO$EMPTY=foo cmd", []string{}, []string{"FOO=foo", "cmd"}},
		// An expansion in the value is fine.
		{"FOO=$ONE BAR=a$EMPTY cmd", []string{"FOO=x", "BAR=a"}, []string{"cmd"}},
		{`FOO="$VAL" cmd`, []string{"FOO=x y"}, []string{"cmd"}},
		// Fields split off an expansion are never assignments either.
		{"${SP}FOO=foo cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"${SP}FOO=foo BAR=bar cmd", []string{}, []string{"FOO=foo", "BAR=bar", "cmd"}},
		// The value of an assignment is not split, as in a shell.
		{"FOO=$SPLIT cmd", []string{"FOO=a BAR=bar"}, []string{"cmd"}},
		{"FOO=x$VAL BAR=$SPLIT cmd", []string{"FOO=xx y", "BAR=a BAR=bar"}, []string{"cmd"}},
		// ... but once the command starts, words are split again.
		{"cmd FOO=$SPLIT", []string{}, []string{"cmd", "FOO=a", "BAR=bar"}},
		{`"FOO=x" BAR=$SPLIT`, []string{}, []string{"FOO=x", "BAR=a", "BAR=bar"}},
		{"FOO\\=$SPLIT", []string{}, []string{"FOO=a", "BAR=bar"}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.Getenv = func(k string) string { return env[k] }
			envs, args, err := p.ParseWithEnvs(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(envs, tt.wantEnvs) {
				t.Errorf("Expected envs %#v, but %#v", tt.wantEnvs, envs)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected args %#v, but %#v", tt.wantArgs, args)
			}
		})
	}
}

func TestParseWithEnvsEmptyExpansion(t *testing.T) {
	env := map[string]string{"EMPTY": "", "SPACE": " \t\n", "VALUE": "a b"}
	tests := []struct {
		line               string
		wantEnvs, wantArgs []string
	}{
		// A command word ends assignment position even if it expands away.
		{"$EMPTY FOO=foo cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"${EMPTY} FOO=foo cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"$SPACE FOO=foo cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"FIRST=first $EMPTY FOO=foo cmd", []string{"FIRST=first"}, []string{"FOO=foo", "cmd"}},
		{"$EMPTY $SPACE FOO=foo cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"$EMPTY FOO=$VALUE cmd", []string{}, []string{"FOO=a", "b", "cmd"}},
		// Empty expansions in assignment values do not end assignment position.
		{"FOO=$EMPTY BAR=bar cmd", []string{"FOO=", "BAR=bar"}, []string{"cmd"}},
		{"FOO=$SPACE BAR=bar cmd", []string{"FOO= \t\n", "BAR=bar"}, []string{"cmd"}},
		{"FOO=foo   BAR=bar cmd", []string{"FOO=foo", "BAR=bar"}, []string{"cmd"}},
		// Quoted empty arguments stay in the command, while unquoted ones disappear.
		{`"$EMPTY" FOO=foo cmd`, []string{}, []string{"", "FOO=foo", "cmd"}},
		{"$EMPTY", []string{}, []string{}},
		{"FOO=foo $EMPTY", []string{"FOO=foo"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.Getenv = func(k string) string { return env[k] }
			envs, args, err := p.ParseWithEnvs(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(envs, tt.wantEnvs) {
				t.Errorf("Expected envs %#v, but %#v", tt.wantEnvs, envs)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected args %#v, but %#v", tt.wantArgs, args)
			}
		})
	}
}

func TestParseWithEnvsSubstitution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh syntax")
	}
	tests := []struct {
		line               string
		wantEnvs, wantArgs []string
	}{
		{"$(echo FOO=foo) cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"`echo FOO=foo` cmd", []string{}, []string{"FOO=foo", "cmd"}},
		{"FOO=$(echo foo) BAR=`echo bar` cmd", []string{"FOO=foo", "BAR=bar"}, []string{"cmd"}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseBacktick = true
			envs, args, err := p.ParseWithEnvs(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(envs, tt.wantEnvs) {
				t.Errorf("Expected envs %#v, but %#v", tt.wantEnvs, envs)
			}
			if !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("Expected args %#v, but %#v", tt.wantArgs, args)
			}
		})
	}
}

func TestSubShellEnv(t *testing.T) {
	myParser := &Parser{
		ParseEnv: true,
	}

	errTmpl := "bad arg parsing:\nexpected: %#v\nactual  : %#v\n"

	t.Run("baseline", func(t *testing.T) {
		args, err := myParser.Parse(`program -f abc.txt`)
		if err != nil {
			t.Fatalf("err should be nil: %v", err)
		}
		expected := []string{"program", "-f", "abc.txt"}
		if len(args) != 3 {
			t.Fatalf(errTmpl, expected, args)
		}
		if args[0] != expected[0] || args[1] != expected[1] || args[2] != expected[2] {
			t.Fatalf(errTmpl, expected, args)
		}
	})

	t.Run("single-quoted", func(t *testing.T) {
		args, err := myParser.Parse(`sh -c 'echo foo'`)
		if err != nil {
			t.Fatalf("err should be nil: %v", err)
		}
		expected := []string{"sh", "-c", "echo foo"}
		if len(args) != 3 {
			t.Fatalf(errTmpl, expected, args)
		}
		if args[0] != expected[0] || args[1] != expected[1] || args[2] != expected[2] {
			t.Fatalf(errTmpl, expected, args)
		}
	})

	t.Run("double-quoted", func(t *testing.T) {
		args, err := myParser.Parse(`sh -c "echo foo"`)
		if err != nil {
			t.Fatalf("err should be nil: %v", err)
		}
		expected := []string{"sh", "-c", "echo foo"}
		if len(args) != 3 {
			t.Fatalf(errTmpl, expected, args)
		}
		if args[0] != expected[0] || args[1] != expected[1] || args[2] != expected[2] {
			t.Fatalf(errTmpl, expected, args)
		}
	})
}

func TestCommentAfterEmptyQuotedWord(t *testing.T) {
	parser := NewParser()
	parser.ParseComment = true
	for _, tc := range []struct {
		line string
		want []string
	}{
		{`echo ''#literal`, []string{"echo", "#literal"}},
		{`echo ""#literal`, []string{"echo", "#literal"}},
		{`echo ''#literal # comment`, []string{"echo", "#literal"}},
		{`echo '' # comment`, []string{"echo", ""}},
		{`echo # comment`, []string{"echo"}},
	} {
		got, err := parser.Parse(tc.line)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Parse(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestEmptyQuotedSubstitution(t *testing.T) {
	for _, substitution := range []string{"$(exit 0)", "`exit 0`"} {
		for _, quote := range []string{`""`, `''`} {
			for _, word := range []string{
				quote + substitution,
				substitution + quote,
				quote + substitution + substitution,
				substitution + quote + substitution,
				quote + substitution + quote,
			} {
				t.Run(word, func(t *testing.T) {
					parser := NewParser()
					parser.ParseBacktick = true
					args, err := parser.Parse("echo " + word + " done")
					if err != nil {
						t.Fatal(err)
					}
					want := []string{"echo", "", "done"}
					if !reflect.DeepEqual(args, want) {
						t.Fatalf("Expected %#v, but %#v", want, args)
					}
				})
			}
		}
		for _, line := range []string{
			"echo " + substitution + " done",
			`echo "" ` + substitution + " done",
			"echo '' " + substitution + " done",
		} {
			t.Run(line, func(t *testing.T) {
				parser := NewParser()
				parser.ParseBacktick = true
				args, err := parser.Parse(line)
				if err != nil {
					t.Fatal(err)
				}
				want := []string{"echo", "done"}
				if strings.Contains(line, `""`) || strings.Contains(line, "''") {
					want = []string{"echo", "", "done"}
				}
				if !reflect.DeepEqual(args, want) {
					t.Fatalf("Expected %#v, but %#v", want, args)
				}
			})
		}
	}
}

func TestEmptyQuotedSubstitutionContent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires printf")
	}
	for _, substitution := range []string{`$(printf '\n')`, "`printf '\\n'`", "$(printf '';)", "`printf '';`"} {
		for _, quote := range []string{`""`, `''`} {
			t.Run(quote+substitution, func(t *testing.T) {
				parser := NewParser()
				parser.ParseBacktick = true
				parser.SetExcludeSeparators(';')
				args, err := parser.Parse("echo " + quote + substitution + " done")
				if err != nil {
					t.Fatal(err)
				}
				want := []string{"echo", "", "done"}
				if !reflect.DeepEqual(args, want) {
					t.Fatalf("Expected %#v, but %#v", want, args)
				}
			})
		}
	}
}

func TestRedirectPrefixWithLineContinuation(t *testing.T) {
	parser := NewParser()
	for _, tt := range []struct {
		line string
		rest string
	}{
		{"cmd 2\\\n> file", "2\\\n> file"},
		{"cmd 1\\\n0> file", "1\\\n0> file"},
		{"cmd \\\n2> file", "2> file"},
	} {
		args, err := parser.Parse(tt.line)
		if err != nil {
			t.Fatal(err)
		}
		if expected := []string{"cmd"}; !reflect.DeepEqual(args, expected) {
			t.Fatalf("Parse(%q): expected %#v, but %#v", tt.line, expected, args)
		}
		if rest := tt.line[parser.Position:]; rest != tt.rest {
			t.Fatalf("Parse(%q): expected rest %q, but %q", tt.line, tt.rest, rest)
		}
	}
}

func TestEnvLineContinuation(t *testing.T) {
	// A backslash-newline is removed before words are split, so it can sit
	// anywhere in a variable reference, as in sh, bash and zsh.
	vars := map[string]string{"FO": "prefix", "FOO": "whole"}
	for _, tt := range []struct {
		line     string
		expected []string
	}{
		{"echo $FO\\\nO", []string{"echo", "whole"}},
		{"echo \"$FO\\\nO\"", []string{"echo", "whole"}},
		{"echo $FO\\\n\\\nO", []string{"echo", "whole"}},
		{"echo ${FO\\\nO}", []string{"echo", "whole"}},
		{"echo ${\\\nFOO}", []string{"echo", "whole"}},
		{"echo ${FOO\\\n}", []string{"echo", "whole"}},
		{"echo $\\\nFOO", []string{"echo", "whole"}},
		{"echo $\\\n{FOO}", []string{"echo", "whole"}},
		{"echo $FOO\\\n-x", []string{"echo", "whole-x"}},
		{"echo '$FO\\\nO'", []string{"echo", "$FO\\\nO"}},
	} {
		parser := NewParser()
		parser.ParseEnv = true
		parser.Getenv = func(k string) string { return vars[k] }
		args, err := parser.Parse(tt.line)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.line, err)
			continue
		}
		if !reflect.DeepEqual(args, tt.expected) {
			t.Errorf("Parse(%q): expected %#v, but %#v", tt.line, tt.expected, args)
		}
	}
}

func TestSubstitutionLineContinuation(t *testing.T) {
	// "$\<newline>(" is "$(" once the line continuation is removed.
	parser := NewParser()
	args, err := parser.Parse("echo $\\\n(ls)")
	if err != nil {
		t.Fatal(err)
	}
	if expected := []string{"echo", "$(ls)"}; !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}

	parser.ParseBacktick = true
	args, err = parser.Parse("echo $\\\n(echo foo)")
	if err != nil {
		t.Fatal(err)
	}
	if expected := []string{"echo", "foo"}; !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v:", expected, args)
	}
}

func TestParseTokensDefault(t *testing.T) {
	tests := []struct {
		line     string
		want     []string
		position int
	}{
		{"pg_dump db -U usr -F c > bck.dump", []string{"pg_dump", "db", "-U", "usr", "-F", "c"}, 23},
		{"cmd 🍺 10>out", []string{"cmd", "🍺"}, 6},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			for _, p := range []*Parser{NewParser(), {}} {
				got, err := p.Parse(tt.line)
				if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != tt.position {
					t.Fatalf("Parse(%q) = %#v, %v, Position=%d; want %#v, nil, %d", tt.line, got, err, p.Position, tt.want, tt.position)
				}
			}
			got, err := Parse(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("package Parse = %#v, %v; want %#v, nil", got, err, tt.want)
			}
		})
	}
	envs, args, err := ParseWithEnvs("A=1 cmd|B=2 next")
	if err != nil || !reflect.DeepEqual(envs, []string{"A=1"}) || !reflect.DeepEqual(args, []string{"cmd"}) {
		t.Fatalf("default ParseWithEnvs = %#v, %#v, %v", envs, args, err)
	}
}

func TestParseTokensWordsAndOperators(t *testing.T) {
	tests := []struct {
		line string
		want []Token
	}{
		{"", []Token{}},
		{"pg_dump db -U usr -F c > bck.dump", []Token{{Value: "pg_dump"}, {Value: "db"}, {Value: "-U"}, {Value: "usr"}, {Value: "-F"}, {Value: "c"}, {Value: ">", Operator: true}, {Value: "bck.dump"}}},
		{"cmd>>out||next 2>&1", []Token{{Value: "cmd"}, {Value: ">>", Operator: true}, {Value: "out"}, {Value: "||", Operator: true}, {Value: "next"}, {Value: "2>&", Operator: true}, {Value: "1"}}},
		{"cmd<<-EOF", []Token{{Value: "cmd"}, {Value: "<<-", Operator: true}, {Value: "EOF"}}},
		{"cmd&&next", []Token{{Value: "cmd"}, {Value: "&&", Operator: true}, {Value: "next"}}},
		{"cmd||next", []Token{{Value: "cmd"}, {Value: "||", Operator: true}, {Value: "next"}}},
		{"cmd;;next", []Token{{Value: "cmd"}, {Value: ";;", Operator: true}, {Value: "next"}}},
		{"cmd;&next", []Token{{Value: "cmd"}, {Value: ";&", Operator: true}, {Value: "next"}}},
		{"cmd<<EOF", []Token{{Value: "cmd"}, {Value: "<<", Operator: true}, {Value: "EOF"}}},
		{"cmd>>out", []Token{{Value: "cmd"}, {Value: ">>", Operator: true}, {Value: "out"}}},
		{"cmd<&0", []Token{{Value: "cmd"}, {Value: "<&", Operator: true}, {Value: "0"}}},
		{"cmd>&1", []Token{{Value: "cmd"}, {Value: ">&", Operator: true}, {Value: "1"}}},
		{"cmd<>file", []Token{{Value: "cmd"}, {Value: "<>", Operator: true}, {Value: "file"}}},
		{"cmd>|out", []Token{{Value: "cmd"}, {Value: ">|", Operator: true}, {Value: "out"}}},
		{"cmd;next", []Token{{Value: "cmd"}, {Value: ";", Operator: true}, {Value: "next"}}},
		{"cmd&next", []Token{{Value: "cmd"}, {Value: "&", Operator: true}, {Value: "next"}}},
		{"cmd|next", []Token{{Value: "cmd"}, {Value: "|", Operator: true}, {Value: "next"}}},
		{"cmd<in", []Token{{Value: "cmd"}, {Value: "<", Operator: true}, {Value: "in"}}},
		{"cmd>out", []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd<<<in &>out ;;&next", []Token{{Value: "cmd"}, {Value: "<<", Operator: true}, {Value: "<", Operator: true}, {Value: "in"}, {Value: "&>", Operator: true}, {Value: "out"}, {Value: ";;", Operator: true}, {Value: "&", Operator: true}, {Value: "next"}}},
		{"cmd 10<<-EOF 2>&1 0<in", []Token{{Value: "cmd"}, {Value: "10<<-", Operator: true}, {Value: "EOF"}, {Value: "2>&", Operator: true}, {Value: "1"}, {Value: "0<", Operator: true}, {Value: "in"}}},
		{"cmd 🍺 10>out|東京", []Token{{Value: "cmd"}, {Value: "🍺"}, {Value: "10>", Operator: true}, {Value: "out"}, {Value: "|", Operator: true}, {Value: "東京"}}},
		{"|cmd>out;", []Token{{Value: "|", Operator: true}, {Value: "cmd"}, {Value: ">", Operator: true}, {Value: "out"}, {Value: ";", Operator: true}}},
		{"cmd \t>\rout\n| next", []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: "out"}, {Value: "|", Operator: true}, {Value: "next"}}},
		{"< < - > > | | & & ; ; &", []Token{{Value: "<", Operator: true}, {Value: "<", Operator: true}, {Value: "-"}, {Value: ">", Operator: true}, {Value: ">", Operator: true}, {Value: "|", Operator: true}, {Value: "|", Operator: true}, {Value: "&", Operator: true}, {Value: "&", Operator: true}, {Value: ";", Operator: true}, {Value: ";", Operator: true}, {Value: "&", Operator: true}}},
		{`cmd "x>y" 'a|b' \; \& \< \> \|`, []Token{{Value: "cmd"}, {Value: "x>y"}, {Value: "a|b"}, {Value: ";"}, {Value: "&"}, {Value: "<"}, {Value: ">"}, {Value: "|"}}},
		{`""|''>out`, []Token{{Value: ""}, {Value: "|", Operator: true}, {Value: ""}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd 2"">out`, []Token{{Value: "cmd"}, {Value: "2"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd>\>out`, []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: ">out"}}},
		{`cmd<"<"`, []Token{{Value: "cmd"}, {Value: "<", Operator: true}, {Value: "<"}}},
		{`cmd<\<`, []Token{{Value: "cmd"}, {Value: "<", Operator: true}, {Value: "<"}}},
		{`cmd $VALUE>out`, []Token{{Value: "cmd"}, {Value: "$VALUE"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd `raw>text|next`>out", []Token{{Value: "cmd"}, {Value: "`raw>text|next`"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd $(raw>text|next)>out`, []Token{{Value: "cmd"}, {Value: "$(raw>text|next)"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`cmd "(x>y)"|next`, []Token{{Value: "cmd"}, {Value: "(x>y)"}, {Value: "|", Operator: true}, {Value: "next"}}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.Getenv = func(string) string { t.Fatal("ParseTokens must not enable environment expansion"); return "" }
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("Parse(%q) = %#v, %v, Position=%d; want %#v, nil, -1", tt.line, got, err, p.Position, tt.want)
			}
			if p.ParseEnv || p.ParseBacktick {
				t.Fatal("ParseTokens changed expansion options")
			}
		})
	}
}

func TestParseTokensExcluded(t *testing.T) {
	tests := []struct {
		line    string
		exclude []rune
		want    []Token
	}{
		{"cmd>out|next", []rune{'>'}, []Token{{Value: "cmd>out"}, {Value: "|", Operator: true}, {Value: "next"}}},
		{"cmd>&out|next", []rune{'&'}, []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: "&out"}, {Value: "|", Operator: true}, {Value: "next"}}},
		{"cmd>|out", []rune{'|'}, []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: "|out"}}},
		{"cmd<<-EOF", []rune{'-'}, []Token{{Value: "cmd"}, {Value: "<<", Operator: true}, {Value: "-EOF"}}},
		{"cmd<>out", []rune{'>'}, []Token{{Value: "cmd"}, {Value: "<", Operator: true}, {Value: ">out"}}},
		{"cmd;;&next", []rune{'&'}, []Token{{Value: "cmd"}, {Value: ";;", Operator: true}, {Value: "&next"}}},
		{"cmd;&next", []rune{'&'}, []Token{{Value: "cmd"}, {Value: ";", Operator: true}, {Value: "&next"}}},
		{"cmd>&1|next", []rune{'>'}, []Token{{Value: "cmd>"}, {Value: "&", Operator: true}, {Value: "1"}, {Value: "|", Operator: true}, {Value: "next"}}},
		{"cmd<in>out", []rune{'<'}, []Token{{Value: "cmd<in"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd>out|next", []rune{';', '&', '|', '<', '>'}, []Token{{Value: "cmd>out|next"}}},
		{"cmd\targ>out", []rune{'\t'}, []Token{{Value: "cmd\targ"}, {Value: ">", Operator: true}, {Value: "out"}}},
	}
	for _, tt := range tests {
		t.Run(tt.line+string(tt.exclude), func(t *testing.T) {
			p := NewParser()
			p.SetExcludeSeparators(tt.exclude...)
			got, err := p.ParseTokens(tt.line)
			if err != nil || !reflect.DeepEqual(got, tt.want) || p.Position != -1 {
				t.Fatalf("Parse = %#v, %v, Position=%d; want %#v, nil, -1", got, err, p.Position, tt.want)
			}
			if !reflect.DeepEqual(p.ExcludedSeparators(), tt.exclude) {
				t.Fatal("exclusions changed")
			}
		})
	}
}

func TestParseTokensWithEnvs(t *testing.T) {
	tests := []struct {
		line     string
		wantEnvs []string
		wantArgs []Token
	}{
		{">out A=1 cmd", []string{}, []Token{{Value: ">", Operator: true}, {Value: "out"}, {Value: "A=1"}, {Value: "cmd"}}},
		{"A=1 cmd|B=2 next", []string{"A=1"}, []Token{{Value: "cmd"}, {Value: "|", Operator: true}, {Value: "B=2"}, {Value: "next"}}},
		{`A=1 cmd "x>y" \| z>out`, []string{"A=1"}, []Token{{Value: "cmd"}, {Value: "x>y"}, {Value: "|"}, {Value: "z"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"A=1|B=2 next", []string{"A=1"}, []Token{{Value: "|", Operator: true}, {Value: "B=2"}, {Value: "next"}}},
		{"A=1 B=2", []string{"A=1", "B=2"}, []Token{}},
		{"A=1;B=2&&C=3", []string{"A=1"}, []Token{{Value: ";", Operator: true}, {Value: "B=2"}, {Value: "&&", Operator: true}, {Value: "C=3"}}},
		{`"A=1"|B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "|", Operator: true}, {Value: "B=2"}}},
		{`A\=1|B=2`, []string{}, []Token{{Value: "A=1"}, {Value: "|", Operator: true}, {Value: "B=2"}}},
		{"", []string{}, []Token{}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			envs, args, err := p.ParseTokensWithEnvs(tt.line)
			if err != nil || !reflect.DeepEqual(envs, tt.wantEnvs) || !reflect.DeepEqual(args, tt.wantArgs) || p.Position != -1 {
				t.Fatalf("ParseWithEnvs = %#v, %#v, %v, Position=%d; want %#v, %#v, nil, -1", envs, args, err, p.Position, tt.wantEnvs, tt.wantArgs)
			}
		})
	}
}

func TestParseTokensExpansion(t *testing.T) {
	env := map[string]string{"VALUE": "a b", "OPS": "x>y|z&&w;v<q", "FD": "10", "ASSIGN": "B=2", "LITERAL": "$(text)|`text`"}
	tests := []struct {
		line     string
		wantEnvs []string
		wantArgs []Token
	}{
		{"A=1 cmd|B=$VALUE next", []string{"A=1"}, []Token{{Value: "cmd"}, {Value: "|", Operator: true}, {Value: "B=a"}, {Value: "b"}, {Value: "next"}}},
		{">out B=$VALUE next", []string{}, []Token{{Value: ">", Operator: true}, {Value: "out"}, {Value: "B=a"}, {Value: "b"}, {Value: "next"}}},
		{"A=1|B=$VALUE next", []string{"A=1"}, []Token{{Value: "|", Operator: true}, {Value: "B=a"}, {Value: "b"}, {Value: "next"}}},
		{"A=$VALUE>out B=$VALUE", []string{"A=a b"}, []Token{{Value: ">", Operator: true}, {Value: "out"}, {Value: "B=a"}, {Value: "b"}}},
		{"cmd $OPS>out", []string{}, []Token{{Value: "cmd"}, {Value: "x>y|z&&w;v<q"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{"cmd $FD>&1", []string{}, []Token{{Value: "cmd"}, {Value: "10"}, {Value: ">&", Operator: true}, {Value: "1"}}},
		{"$ASSIGN|next", []string{}, []Token{{Value: "B=2"}, {Value: "|", Operator: true}, {Value: "next"}}},
		{"cmd $LITERAL>out", []string{}, []Token{{Value: "cmd"}, {Value: "$(text)|`text`"}, {Value: ">", Operator: true}, {Value: "out"}}},
		{`A=1 cmd|B="$VALUE" next`, []string{"A=1"}, []Token{{Value: "cmd"}, {Value: "|", Operator: true}, {Value: "B=a b"}, {Value: "next"}}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			p := NewParser()
			p.ParseEnv = true
			p.Getenv = func(k string) string { return env[k] }
			envs, args, err := p.ParseTokensWithEnvs(tt.line)
			if err != nil || !reflect.DeepEqual(envs, tt.wantEnvs) || !reflect.DeepEqual(args, tt.wantArgs) || p.Position != -1 {
				t.Fatalf("ParseWithEnvs = %#v, %#v, %v, Position=%d; want %#v, %#v, nil, -1", envs, args, err, p.Position, tt.wantEnvs, tt.wantArgs)
			}
			// Parse uses the same tokenizer, without assignment-position semantics.
			if tt.line == "cmd $OPS>out" {
				got, err := p.ParseTokens(tt.line)
				if err != nil || !reflect.DeepEqual(got, []Token{{Value: "cmd"}, {Value: "x>y|z&&w;v<q"}, {Value: ">", Operator: true}, {Value: "out"}}) || p.Position != -1 {
					t.Fatalf("Parse expansion = %#v, %v, Position=%d", got, err, p.Position)
				}
			}
		})
	}
}

func TestParseTokensComments(t *testing.T) {
	p := NewParser()
	p.ParseComment = true
	got, err := p.ParseTokens("cmd># ignored > |\nnext|\"#literal\" x#word")
	want := []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: "next"}, {Value: "|", Operator: true}, {Value: "#literal"}, {Value: "x#word"}}
	if err != nil || !reflect.DeepEqual(got, want) || p.Position != -1 {
		t.Fatalf("Parse = %#v, %v, Position=%d; want %#v, nil, -1", got, err, p.Position, want)
	}
}

func TestParseTokensErrors(t *testing.T) {
	for _, line := range []string{"cmd|\"unterminated", "cmd>'unterminated", "cmd|`unterminated", "cmd>$(unterminated", "cmd>(raw)", "cmd>)", "cmd>out\\"} {
		t.Run(line, func(t *testing.T) {
			p := NewParser()
			args, err := p.ParseTokens(line)
			if err == nil || err.Error() != "invalid command line string" || args != nil {
				t.Fatalf("Parse = %#v, %v; want nil, invalid command line string", args, err)
			}
			envs, args, err := p.ParseTokensWithEnvs(line)
			if err == nil || err.Error() != "invalid command line string" || envs != nil || args != nil {
				t.Fatalf("ParseWithEnvs = %#v, %#v, %v; want nil, nil, invalid command line string", envs, args, err)
			}
		})
	}
}

func TestParseTokensReuse(t *testing.T) {
	p := NewParser()
	for i := 0; i < 3; i++ {
		words, err := p.Parse("cmd>out")
		if err != nil || !reflect.DeepEqual(words, []string{"cmd"}) || p.Position != 3 {
			t.Fatalf("legacy %#v %v pos=%d", words, err, p.Position)
		}
		got, err := p.ParseTokens("cmd>out")
		want := []Token{{Value: "cmd"}, {Value: ">", Operator: true}, {Value: "out"}}
		if err != nil || !reflect.DeepEqual(got, want) || p.Position != -1 {
			t.Fatalf("tokens %#v %v pos=%d", got, err, p.Position)
		}
		got, err = p.ParseTokens(`cmd|"unterminated`)
		if err == nil || got != nil || p.Position != -1 {
			t.Fatalf("error %#v %v pos=%d", got, err, p.Position)
		}
	}
}

func TestNestedSubstitution(t *testing.T) {
	// A '(' inside $(...) opens a nested group, so the substitution ends
	// only at the matching ')', as in sh.
	for _, tt := range []struct {
		line     string
		expected []string
	}{
		{`echo $(dirname $(pwd))`, []string{"echo", "$(dirname $(pwd))"}},
		{`echo a$(b $(c) d)e f`, []string{"echo", "a$(b $(c) d)e", "f"}},
		{`echo $(a $(b $(c)))`, []string{"echo", "$(a $(b $(c)))"}},
		{`echo $((1 + 2))`, []string{"echo", "$((1 + 2))"}},
	} {
		args, err := Parse(tt.line)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.line, err)
			continue
		}
		if !reflect.DeepEqual(args, tt.expected) {
			t.Errorf("Parse(%q): expected %#v, but %#v", tt.line, tt.expected, args)
		}
	}

	// A nested group that is not closed leaves the substitution open.
	for _, line := range []string{`echo $(a $(b)`, `echo $(a (b)`, `echo $(a) b)`} {
		if args, err := Parse(line); err == nil {
			t.Errorf("Parse(%q): expected an error, but %#v", line, args)
		}
	}

	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	parser := NewParser()
	parser.ParseBacktick = true
	args, err := parser.Parse(`echo $(echo $(echo foo)bar) baz`)
	if err != nil {
		t.Fatal(err)
	}
	if expected := []string{"echo", "foobar", "baz"}; !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v", expected, args)
	}
}

func TestQuotedParenInSubstitution(t *testing.T) {
	// A quoted '(' or ')' inside $(...) is part of the command, as in sh.
	for _, tt := range []struct {
		line     string
		expected []string
	}{
		{`echo $(echo ")")`, []string{"echo", `$(echo ")")`}},
		{`echo $(echo ')') x`, []string{"echo", `$(echo ')')`, "x"}},
		{`echo $(grep "(" f)`, []string{"echo", `$(grep "(" f)`}},
		{`echo $(echo "it's)")`, []string{"echo", `$(echo "it's)")`}},
		{`echo $(echo 'a\')`, []string{"echo", `$(echo 'a\')`}},
		{`echo $(echo "a\")")`, []string{"echo", `$(echo "a\")")`}},
		{`echo $(echo \))`, []string{"echo", `$(echo \))`}},
	} {
		args, err := Parse(tt.line)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.line, err)
			continue
		}
		if !reflect.DeepEqual(args, tt.expected) {
			t.Errorf("Parse(%q): expected %#v, but %#v", tt.line, tt.expected, args)
		}
	}

	// A quote that is not closed leaves the substitution open.
	for _, line := range []string{`echo $(echo ")"`, `echo $(echo ')'`, `echo $(echo ")`} {
		if args, err := Parse(line); err == nil {
			t.Errorf("Parse(%q): expected an error, but %#v", line, args)
		}
	}

	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	parser := NewParser()
	parser.ParseBacktick = true
	args, err := parser.Parse(`echo $(printf '%s)' a) b`)
	if err != nil {
		t.Fatal(err)
	}
	if expected := []string{"echo", "a)", "b"}; !reflect.DeepEqual(args, expected) {
		t.Fatalf("Expected %#v, but %#v", expected, args)
	}
}

func TestNestedQuotesInSubstitution(t *testing.T) {
	// A $(...) or `...` inside double quotes has quotes of its own, as in sh.
	for _, tt := range []struct {
		word string
		want string
	}{
		{`$(echo "$(echo "it's")")`, `it's`},
		{`$(echo "$(echo ")")")`, `)`},
		{`$(echo "$(echo "(")")`, `(`},
		{`$(echo "$(echo '"')")`, `"`},
		{`$(echo "$( (echo "a)") )")`, `a)`},
		{`$(echo "$(echo "$(echo "it's")")")`, `it's`},
		{"$(echo \"`echo \"it's\"`\")", `it's`},
		{"$(echo \"`echo \\\"it's\\\"`\")", `it's`},
		// These do not open anything inside double quotes.
		{`$(echo "it's (")`, `it's (`},
		{`$(echo "\$(")`, `$(`},
		{"$(echo \"\\`\")", "`"},
	} {
		line := "echo " + tt.word + " done"
		args, err := Parse(line)
		if err != nil {
			t.Errorf("Parse(%q): %v", line, err)
		} else if expected := []string{"echo", tt.word, "done"}; !reflect.DeepEqual(args, expected) {
			t.Errorf("Parse(%q): expected %#v, but %#v", line, expected, args)
		}

		if runtime.GOOS == "windows" {
			continue // requires sh
		}
		parser := NewParser()
		parser.ParseBacktick = true
		args, err = parser.Parse(line)
		if err != nil {
			t.Errorf("Parse(%q) with ParseBacktick: %v", line, err)
		} else if expected := []string{"echo", tt.want, "done"}; !reflect.DeepEqual(args, expected) {
			t.Errorf("Parse(%q) with ParseBacktick: expected %#v, but %#v", line, expected, args)
		}
	}

	// "$$" is a variable, so the '(' after it opens nothing. Not run, because
	// the bash 3.2 of macOS can't parse this line.
	args, err := Parse(`echo $(echo "$$(")`)
	if err != nil {
		t.Fatal(err)
	}
	if expected := []string{"echo", `$(echo "$$(")`}; !reflect.DeepEqual(args, expected) {
		t.Errorf("Expected %#v, but %#v", expected, args)
	}

	// A nested substitution that is not closed leaves the outer one open.
	for _, line := range []string{`echo $(echo "$(echo ")`, `echo $(echo "$(echo a")`, "echo $(echo \"`echo a\")"} {
		if args, err := Parse(line); err == nil {
			t.Errorf("Parse(%q): expected an error, but %#v", line, args)
		}
	}
}
