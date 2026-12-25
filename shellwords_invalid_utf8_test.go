package shellwords

import (
	"reflect"
	"testing"
)

// Invalid UTF-8 bytes in the line must survive parsing unchanged, as a
// shell passes them through, instead of becoming U+FFFD.
func TestParseInvalidUTF8(t *testing.T) {
	for _, tt := range []struct {
		line string
		want []string
	}{
		{"echo \xff\xfe", []string{"echo", "\xff\xfe"}},
		{"echo 'a\xffb'", []string{"echo", "a\xffb"}},
		{`echo "a` + "\xff" + `b"`, []string{"echo", "a\xffb"}},
		{"echo a\\\xffb", []string{"echo", "a\xffb"}},
	} {
		got, err := Parse(tt.line)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tt.line, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Parse(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}
