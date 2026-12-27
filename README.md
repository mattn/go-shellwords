# go-shellwords

[![codecov](https://codecov.io/gh/mattn/go-shellwords/branch/master/graph/badge.svg)](https://codecov.io/gh/mattn/go-shellwords)
[![Build Status](https://travis-ci.org/mattn/go-shellwords.svg?branch=master)](https://travis-ci.org/mattn/go-shellwords)
[![PkgGoDev](https://pkg.go.dev/badge/github.com/mattn/go-shellwords)](https://pkg.go.dev/github.com/mattn/go-shellwords)
[![ci](https://github.com/mattn/go-shellwords/actions/workflows/ci.yml/badge.svg)](https://github.com/mattn/go-shellwords/actions/workflows/ci.yml)

Parse line as shell words.

## Usage

```go
args, err := shellwords.Parse("./foo --bar=baz")
// args should be ["./foo", "--bar=baz"]
```

```go
envs, args, err := shellwords.ParseWithEnvs("FOO=foo BAR=baz ./foo --bar=baz")
// envs should be ["FOO=foo", "BAR=baz"]
// args should be ["./foo", "--bar=baz"]
```

```go
os.Setenv("FOO", "bar")
p := shellwords.NewParser()
p.ParseEnv = true
args, err := p.Parse("./foo $FOO")
// args should be ["./foo", "bar"]
```

```go
p := shellwords.NewParser()
p.ParseBacktick = true
args, err := p.Parse("./foo `echo $SHELL`")
// args should be ["./foo", "/bin/bash"]
```

```go
shellwords.ParseBacktick = true
p := shellwords.NewParser()
args, err := p.Parse("./foo `echo $SHELL`")
// args should be ["./foo", "/bin/bash"]
```

```go
p := shellwords.NewParser()
p.ParseComment = true
args, err := p.Parse("./foo # comment")
// args should be ["./foo"]
```

```go
p := shellwords.NewParser()
p.SetExcludeSeparators('\t', ';')
```

To read the complete word/operator stream, use the separate typed API:

```go
p := shellwords.NewParser()
tokens, err := p.ParseTokens(`cmd 2>&1 | "|"`)
// tokens: []shellwords.Token{
//     {Value: "cmd"},
//     {Value: "2>&", Operator: true},
//     {Value: "1"},
//     {Value: "|", Operator: true},
//     {Value: "|"},
// }
// p.Position is -1 after a successful complete parse.
```

`Token` has `Value string` and `Operator bool` fields. Only unquoted,
unescaped, unexcluded operators in the input have `Operator: true`.
Quoted or escaped punctuation and values produced by expansion are words,
even when their values are identical to operators. Word values have the
usual quote removal and any explicitly enabled expansion; they are not
reversible source text.

An adjacent, nonempty word made entirely of unquoted, unescaped ASCII digits
is kept as part of a redirect beginning with `<` or `>`. Its spelling is
preserved: `0010<<-EOF` produces the operator `0010<<-` and the word `EOF`.
In `2 >&1`, the separated `2` stays a word; quoted or expanded digits also
stay words. The target `1` or `-` is a word. Numeric words before `|`, `&`
or `&>` remain separate. Unquoted backslash-newline continuations preserve
logical adjacency, including inside a descriptor or multi-character operator.

Operators use the longest match from `<<-`, `&&`, `||`, `;;`, `;&`, `<<`,
`>>`, `<&`, `>&`, `<>`, `>|`, `;`, `&`, `|`, `<`, `>`, and `&>`.
Other combinations decompose into that finite set: `<<<` becomes `<<`, `<`;
`;;&` becomes `;;`, `&`; `|&` becomes `|`, `&`; and `&>>` becomes `&>`, `>`.
This is lexical decomposition, not support for those shell constructs.
`SetExcludeSeparators` takes priority at every character, including within
multi-character operators: excluding `>` makes `cmd>out|next` return the
word `cmd>out`, the operator `|`, and the word `next`.

`ParseTokensWithEnvs` additionally returns a single leading assignment list,
using the assignment expansion rules of `ParseWithEnvs`:

```go
envs, tokens, err := p.ParseTokensWithEnvs("A=1 cmd|B=2 next")
// envs: ["A=1"]
// tokens: [{Value:"cmd"}, {Value:"|", Operator:true},
//          {Value:"B=2"}, {Value:"next"}]
```

Any operator permanently ends the assignment prefix. It does not restart
after a pipe or skip redirection targets: `>out A=1 cmd` has no leading
assignments. With `ParseEnv` enabled and `Getenv("VALUE")` returning `"a b"`,
`A=$VALUE>out B=$VALUE` gives envs `["A=a b"]`, the operator `>`, and words
`out`, `B=a`, `b`. `ParseTokens` itself uses `Parse` word splitting instead
of assignment-value rules. Quoting, escaping or expanding an assignment's
name or `=` makes it a word; quoting its value is allowed. An empty expanded
command word still ends the assignment prefix.

These methods use the existing `ParseEnv`, `Getenv`, `ParseComment`,
`ParseBacktick`, `Dir` and exclusion settings without changing them.
They do not enable expansion. Leave `ParseBacktick` false to avoid command
execution; when true, existing command substitution still runs commands.
Disabled backtick and `$(...)` regions remain literal words. Expansion output
is never reinterpreted as operator, descriptor or comment syntax.

This API tokenizes a finite set of operators; it does not validate shell
syntax, build an AST, execute pipelines or redirections, process here-documents,
or add parenthesis syntax. Empty input returns a non-nil empty slice, and
invalid input returns nil tokens and the existing error. Legacy `Parse` and
`ParseWithEnvs`, including the package-level functions, keep their signatures,
string results and first-operator truncation/`Position` behavior. Calls to the
typed methods do not change the mode of later legacy calls.

This replaces the unreleased `ParseOperators` flag proposed earlier in this
PR. Callers trying that preview should switch to the typed methods; it is
not a source-compatible continuation of the preview flag.

# Thanks

This is based on cpan module [Parse::CommandLine](https://metacpan.org/pod/Parse::CommandLine).

# License

under the MIT License: http://mattn.mit-license.org/2017

# Author

Yasuhiro Matsumoto (a.k.a mattn)
