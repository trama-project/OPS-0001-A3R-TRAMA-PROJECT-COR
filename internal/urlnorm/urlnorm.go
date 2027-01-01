// Package urlnorm validates and normalizes the repository URLs stored in the
// loom manifest.
//
// Normalize returns a scheme-less "host/path" form: https://host/a/b,
// ssh://git@host/a/b and git@host:a/b all normalize to host/a/b, so the
// manifest can detect the same repository across transports. Hosts are
// lowercased; the path keeps its case (GitHub's case-insensitivity is not
// assumed). A userinfo in https and passwords in any scheme are rejected; the
// final ".git", trailing slashes and default ports (443 for https, 22 for ssh)
// are removed.
//
// Paths reject ".", ".." and empty segments because the normalized form may be
// used as a folder name, and they must not be able to escape it.
package urlnorm

import (
	"net/url"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

// Transport values accepted by --transport.
const (
	TransportSSH   = "ssh"
	TransportHTTPS = "https"
)

// Policy lists the exceptions that only tests use.
type Policy struct {
	// AllowFile accepts file:// URLs. Normalize still rejects them.
	AllowFile bool
}

// ForTransport returns the URL to clone for the requested transport without
// changing the repository it points to. An empty transport keeps raw as
// written. The boolean is false when raw cannot be converted and must be
// used as written. A URL already in the requested transport is returned as
// written without warning, even with a non-default port or another user.
func ForTransport(raw, transport string) (string, bool) {
	if transport == "" {
		return raw, true
	}
	if transport != TransportSSH && transport != TransportHTTPS {
		return raw, false
	}

	current, ok := transportOf(raw)
	if !ok {
		return raw, false
	}
	if current == transport {
		return raw, true
	}

	var candidate string
	switch {
	case current == TransportHTTPS && transport == TransportSSH:
		host, path, ok := parseHTTPSTransport(raw)
		if !ok {
			return raw, false
		}
		candidate = "git@" + host + ":" + path
	case current == TransportSSH && transport == TransportHTTPS:
		host, path, ok := parseSSHTransport(raw)
		if !ok {
			return raw, false
		}
		candidate = "https://" + host + path
	default:
		return raw, false
	}

	if !sameNormalized(raw, candidate) {
		return raw, false
	}
	return candidate, true
}

// transportOf identifies the transport of raw without normalizing it.
func transportOf(raw string) (string, bool) {
	if strings.HasPrefix(raw, "git@") {
		return TransportSSH, true
	}
	sep := strings.Index(raw, "://")
	if sep <= 0 {
		return "", false
	}
	switch strings.ToLower(raw[:sep]) {
	case "https":
		return TransportHTTPS, true
	case "ssh":
		return TransportSSH, true
	default:
		return "", false
	}
}

// parseHTTPSTransport extracts the host as written and the path without its
// leading slash when an https URL can be converted to ssh.
func parseHTTPSTransport(raw string) (string, string, bool) {
	sep := strings.Index(raw, "://")
	rest := raw[sep+3:]
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return "", "", false
	}
	authority := rest[:slash]
	if authority == "" || strings.ContainsAny(authority, "@?#\\[]") {
		return "", "", false
	}

	host := authority
	if colon := strings.LastIndexByte(authority, ':'); colon >= 0 {
		if strings.Count(authority, ":") != 1 {
			return "", "", false
		}
		host = authority[:colon]
		port := authority[colon+1:]
		if host == "" || port != "443" {
			return "", "", false
		}
	}
	if host == "" || strings.Contains(host, ":") {
		return "", "", false
	}

	rawPath := rest[slash:]
	if strings.ContainsAny(rawPath, "%?#\\") {
		return "", "", false
	}
	path := rawPath[1:]
	if path == "" || strings.HasPrefix(path, "~") || strings.HasPrefix(path, "/") {
		return "", "", false
	}
	return host, path, true
}

// parseSSHTransport extracts the host as written and a path starting with a
// slash when an ssh or scp-like URL can be converted to https.
func parseSSHTransport(raw string) (string, string, bool) {
	if strings.HasPrefix(raw, "git@") {
		rest := raw[4:]
		colon := strings.IndexByte(rest, ':')
		if colon <= 0 || colon == len(rest)-1 {
			return "", "", false
		}
		host := rest[:colon]
		path := rest[colon+1:]
		if host == "" || strings.ContainsAny(host, ":@/[]") {
			return "", "", false
		}
		if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") || strings.ContainsAny(path, "%?#\\") {
			return "", "", false
		}
		return host, "/" + path, true
	}

	sep := strings.Index(raw, "://")
	rest := raw[sep+3:]
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return "", "", false
	}
	authority := rest[:slash]
	path := rest[slash:]
	if authority == "" || strings.ContainsAny(authority, "?#\\") {
		return "", "", false
	}
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		user := authority[:at]
		if user != "git" {
			return "", "", false
		}
		authority = authority[at+1:]
	}
	if authority == "" || strings.ContainsAny(authority, "[]") {
		return "", "", false
	}

	host := authority
	if strings.Contains(authority, ":") {
		colon := strings.LastIndexByte(authority, ':')
		if strings.Count(authority, ":") != 1 {
			return "", "", false
		}
		host = authority[:colon]
		port := authority[colon+1:]
		if host == "" || port != "22" {
			return "", "", false
		}
	}
	if host == "" || strings.Contains(host, ":") {
		return "", "", false
	}

	if strings.ContainsAny(path, "%?#\\") {
		return "", "", false
	}
	restPath := path[1:]
	if restPath == "" || strings.HasPrefix(restPath, "~") {
		return "", "", false
	}
	return host, path, true
}

// sameNormalized reports whether raw and candidate normalize to the same
// repository.
func sameNormalized(raw, candidate string) bool {
	in, err := NormalizeWith(raw, Policy{})
	if err != nil {
		return false
	}
	out, err := NormalizeWith(candidate, Policy{})
	if err != nil {
		return false
	}
	return in == out
}

// Normalize returns the canonical host/path form of raw.
func Normalize(raw string) (string, error) {
	return NormalizeWith(raw, Policy{})
}

// NormalizeWith is Normalize with a policy. Under Policy.AllowFile a valid
// file URL returns a stable "file:<host>/<path>" form so tests can compare
// local remotes; production never enables it.
func NormalizeWith(raw string, policy Policy) (string, error) {
	if policy.AllowFile {
		if u, err := url.Parse(raw); err == nil && strings.EqualFold(u.Scheme, "file") {
			if err := validateFile(u); err != nil {
				return "", err
			}
			path, err := cleanPath(u.Path)
			if err != nil {
				return "", err
			}
			return "file:" + strings.ToLower(u.Host) + "/" + path, nil
		}
	}

	if strings.HasPrefix(strings.ToLower(raw), "ext::") {
		return "", schemeError("ext")
	}
	if raw == "" || hasForbidden(raw) {
		return "", invalidError()
	}

	if strings.HasPrefix(raw, "git@") {
		return normalizeSCP(raw)
	}

	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return "", invalidError()
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https":
		if u.User != nil {
			return "", invalidError()
		}
		return normalizeURL(scheme, u)
	case "ssh":
		if u.User != nil {
			if _, hasPassword := u.User.Password(); hasPassword {
				return "", invalidError()
			}
		}
		return normalizeURL(scheme, u)
	case "file":
		return "", schemeError("file")
	default:
		return "", schemeError(scheme)
	}
}

// normalizeURL canonicalizes a parsed https or ssh URL.
func normalizeURL(scheme string, u *url.URL) (string, error) {
	if u.Host == "" {
		return "", invalidError()
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", invalidError()
	}
	if hasForbidden(u.Path) {
		return "", invalidError()
	}
	if err := checkHost(u); err != nil {
		return "", err
	}

	host := strings.ToLower(u.Host)
	if port := u.Port(); port != "" && isDefaultPort(scheme, port) {
		host = strings.TrimSuffix(host, ":"+port)
	}

	path, err := cleanPath(u.Path)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", invalidError()
	}
	return host + "/" + path, nil
}

// normalizeSCP canonicalizes a git@host:path URL.
func normalizeSCP(raw string) (string, error) {
	rest := strings.TrimPrefix(raw, "git@")
	colon := strings.IndexByte(rest, ':')
	if colon <= 0 || colon == len(rest)-1 {
		return "", invalidError()
	}

	host := strings.ToLower(rest[:colon])
	path := rest[colon+1:]
	if host == "" || strings.ContainsAny(host, "/@") || hasForbidden(host) {
		return "", invalidError()
	}

	path, err := cleanPath(path)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", invalidError()
	}
	return host + "/" + path, nil
}

// cleanPath removes the leading slash, trailing slashes and the final ".git",
// then rejects empty, "." and ".." segments.
func cleanPath(path string) (string, error) {
	path = strings.TrimLeft(path, "/")
	path = strings.TrimRight(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.TrimRight(path, "/")
	if path == "" {
		return "", nil
	}

	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", invalidError()
		}
	}
	return path, nil
}

// checkHost rejects control characters in the decoded host.
func checkHost(u *url.URL) error {
	host, err := url.PathUnescape(u.Hostname())
	if err != nil || hasForbidden(host) {
		return invalidError()
	}
	return nil
}

// isDefaultPort reports whether port is the scheme's default.
func isDefaultPort(scheme, port string) bool {
	switch scheme {
	case "https":
		return port == "443"
	case "ssh":
		return port == "22"
	default:
		return false
	}
}

// hasForbidden reports spaces and control characters (< 0x20 and 0x7F).
func hasForbidden(s string) bool {
	for _, r := range s {
		if r == ' ' || r < 0x20 || r == 0x7F {
			return true
		}
	}
	return false
}

// Validate reports whether raw is an acceptable repository URL under policy.
func Validate(raw string, policy Policy) error {
	_, err := NormalizeWith(raw, policy)
	return err
}

// validateFile checks a parsed file:// URL accepted by Policy.AllowFile.
func validateFile(u *url.URL) error {
	if u.User != nil {
		return invalidError()
	}
	if hasForbidden(u.Path) {
		return invalidError()
	}
	if err := checkHost(u); err != nil {
		return err
	}

	path, err := cleanPath(u.Path)
	if err != nil {
		return err
	}
	if path == "" {
		return invalidError()
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return invalidError()
	}

	return nil
}

func invalidError() *failure.Error {
	return failure.New(failure.CodeURLInvalid, "error.url.invalid", nil)
}

func schemeError(scheme string) *failure.Error {
	return failure.New(failure.CodeURLScheme, "error.url.scheme", map[string]string{"scheme": scheme})
}
