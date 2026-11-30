package web

import (
	"net/url"
	"strings"
)

// parseRepo gives the owner and name of a repo from "owner/name" or from a
// github.com URL, with or without scheme. A URL can have more path, such as
// "/pull/5": parseRepo keeps the first two parts. It removes a ".git" suffix
// from the name.
func parseRepo(s string) (owner, name string, ok bool) {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	var parts []string
	switch {
	case strings.Contains(s, "://") || strings.HasPrefix(lower, "github.com/") || strings.HasPrefix(lower, "www.github.com/"):
		if !strings.Contains(s, "://") {
			s = "https://" + s
		}
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return "", "", false
		}
		if h := strings.ToLower(u.Host); h != "github.com" && h != "www.github.com" {
			return "", "", false
		}
		parts = strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 {
			return "", "", false
		}
	default:
		parts = strings.Split(s, "/")
		if len(parts) != 2 {
			return "", "", false
		}
	}
	parts[1] = strings.TrimSuffix(parts[1], ".git")
	if !validPart(parts[0]) || !validPart(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// validPart tells if s can be the owner or the name of a repo: letters,
// digits, ".", "_" and "-", but not "." or "..".
func validPart(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	return strings.Trim(s, repoChars) == ""
}

// repoChars are the characters of a repo owner or name.
const repoChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-"
