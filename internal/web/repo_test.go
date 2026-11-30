package web

import "testing"

func TestParseRepo(t *testing.T) {
	ok := map[string]string{
		"o/r":                            "o/r",
		"  example-org/example-repo  ":   "example-org/example-repo",
		"https://github.com/o/r":         "o/r",
		"http://github.com/o/r/":         "o/r",
		"https://www.github.com/o/r.git": "o/r",
		"github.com/o/r/pulls":           "o/r",
		"https://github.com/o/r/pull/5":  "o/r",
		"https://github.com/o/r?tab=x#y": "o/r",
		"HTTPS://GitHub.com/o/r":         "o/r",
		"o/my.repo_1":                    "o/my.repo_1",
		"o/r.git":                        "o/r",
	}
	for in, want := range ok {
		owner, name, valid := parseRepo(in)
		if !valid || owner+"/"+name != want {
			t.Errorf("parseRepo(%q) = %q, %q, %v; want %q", in, owner, name, valid, want)
		}
	}
	for _, in := range []string{"", "o", "o/", "/r", "o/..", "./r", "o/r/x", "o r/x", "o/r!",
		"https://gitlab.com/o/r", "https://github.com/o", "ftp://github.com/o/r", "https://github.com.evil/o/r",
		"https://github.com/o/.git"} {
		if owner, name, valid := parseRepo(in); valid {
			t.Errorf("parseRepo(%q) = %q, %q, true; want false", in, owner, name)
		}
	}
}
