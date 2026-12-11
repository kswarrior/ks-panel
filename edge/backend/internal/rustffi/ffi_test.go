package rustffi

import (
	"encoding/json"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func refParseTarListTotal(raw string) int64 {
	var total int64
	for _, ln := range strings.Split(raw, "\n") {
		fields := strings.Fields(strings.TrimRight(strings.TrimSpace(ln), "\r"))
		if len(fields) < 3 {
			continue
		}
		if size, err := strconv.ParseInt(fields[2], 10, 64); err == nil && size > 0 {
			total += size
		}
	}
	return total
}

func refNormalizeJSON(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	var js json.RawMessage
	if json.Unmarshal([]byte(s), &js) != nil {
		return ""
	}
	return s
}

func refSubstitute(v string, env map[string]string) string {
	if env == nil || (!strings.Contains(v, "{{") && !strings.Contains(v, "${") && !strings.Contains(v, "$(")) {
		return v
	}
	for k, val := range env {
		if strings.Contains(v, "{{") {
			v = strings.ReplaceAll(v, "{{"+k+"}}", val)
		}
		if strings.Contains(v, "${") {
			v = strings.ReplaceAll(v, "${"+k+"}", val)
		}
		if strings.Contains(v, "$(") {
			v = strings.ReplaceAll(v, "$("+k+")", val)
		}
	}
	return v
}

func TestNormalizeJSONMatchesGo(t *testing.T) {
	cases := []string{
		"", " ", "\n\t", "{}", "[]", "null", "true", "false", "0", "-0", "1e999",
		"01", "1.", ".1", "+1", "NaN", "Infinity", `{"a":1}`, `{"a":1,}`, `[1,]`,
		`{"a":}`, `{"a" "b"}`, `{"a":"\ud800"}`, `{"a":"\ud800\udc00"}`, `{"a":"\udc00"}`,
		`{"a":"\x"}`, "{\"a\":\"\x01\"}", "{\"a\":\"\u0085\"}", "\u00a0{}",
		"{} trailing", `{"nested":[{"x":[null,true,false,{"y":1e-3}]}]}`,
		strings.Repeat("[", 10000) + strings.Repeat("]", 10000),
		strings.Repeat("[", 10001) + strings.Repeat("]", 10001),
		strings.Repeat("[", 10001) + strings.Repeat("]", 10000),
	}
	rng := rand.New(rand.NewSource(1))
	alphabet := []byte(`{}[]",:.-+eE0123456789 truefalsn\ uabcdefABCDEF` + "\t\r\n\x01\x7f\xc3\xa9\xff")
	for i := 0; i < 3000; i++ {
		n := rng.Intn(120)
		b := make([]byte, n)
		for j := range b {
			b[j] = alphabet[rng.Intn(len(alphabet))]
		}
		cases = append(cases, string(b))
	}
	for _, in := range cases {
		want, got := refNormalizeJSON(in), NormalizeJSON(in)
		if got != want {
			t.Fatalf("NormalizeJSON(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseTarListTotalMatchesGo(t *testing.T) {
	cases := []string{
		"", "\n", "a b", "a b 5", "a b -5", "a b +5", "a b 005", "a b 0x10",
		"  a   b   7  \r\n", "\u00a0a\u00a0b\u00a007\u00a0x", "a\tb\t9\n",
		"a b 9223372036854775807\na b 1\n", "a b -9223372036854775808\n",
		"a b 9223372036854775808\n", "a b 18446744073709551616\n",
		"\xff a b 7\n", "a b \xff\n", "a b 7\r\r\n", "a\u3000b\u30009\u3000",
	}
	rng := rand.New(rand.NewSource(2))
	words := []string{"a", "bb", "ccc", "0", "7", "-3", "+4", "9223372036854775807",
		"9223372036854775808", "é", "日", "\xff", "x", "00"}
	for i := 0; i < 3000; i++ {
		var b strings.Builder
		for lines := rng.Intn(8); lines >= 0; lines-- {
			fields := rng.Intn(6)
			for f := 0; f < fields; f++ {
				if f > 0 {
					switch rng.Intn(4) {
					case 0:
						b.WriteByte(' ')
					case 1:
						b.WriteByte('\t')
					case 2:
						b.WriteString("\u00a0")
					default:
						b.WriteString("  ")
					}
				}
				b.WriteString(words[rng.Intn(len(words))])
			}
			if rng.Intn(2) == 0 {
				b.WriteByte('\r')
			}
			b.WriteByte('\n')
		}
		cases = append(cases, b.String())
	}
	for _, in := range cases {
		want, got := refParseTarListTotal(in), ParseTarListTotal(in)
		if got != want {
			t.Fatalf("ParseTarListTotal(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestSubstituteFastPathMatchesGo(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	keys := []string{"A", "B", "TAG_1", "IMAGE", "", "x"}
	vals := []string{"v", "", "nginx:alpine", "123", "path/to/file", "日本語"}
	for i := 0; i < 2000; i++ {
		env := map[string]string{}
		for _, k := range keys {
			if rng.Intn(2) == 0 {
				env[k] = vals[rng.Intn(len(vals))]
			}
		}
		var b strings.Builder
		for parts := rng.Intn(12); parts >= 0; parts-- {
			switch rng.Intn(5) {
			case 0:
				b.WriteString("{{" + keys[rng.Intn(len(keys))] + "}}")
			case 1:
				b.WriteString("${" + keys[rng.Intn(len(keys))] + "}")
			case 2:
				b.WriteString("$(" + keys[rng.Intn(len(keys))] + ")")
			case 3:
				b.WriteString(" literal ")
			default:
				b.WriteString("${{{}}")
			}
		}
		in := b.String()
		want, got := refSubstitute(in, env), Substitute(in, env)
		if got != want {
			t.Fatalf("Substitute(%q, %v) = %q, want %q", in, env, got, want)
		}
	}
}

func TestSubstituteFallbackSingleKey(t *testing.T) {
	cases := []struct {
		in   string
		key  string
		val  string
		want string
	}{
		{"{{A}}", "A", "{{B}}", "{{B}}"},
		{"{{{A}}}", "A", "x", "{x}"},
		{"${A}$(A)", "A", "$", "$$"},
		{"{{A}}{{A}}", "A", "", ""},
		{"{{A-B}}", "A-B", "x", "x"},
	}
	for _, c := range cases {
		env := map[string]string{c.key: c.val}
		if got := Substitute(c.in, env); got != refSubstitute(c.in, env) || got != c.want {
			t.Fatalf("Substitute(%q, %v) = %q, want %q", c.in, env, got, c.want)
		}
	}
}
