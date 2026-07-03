package domain

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"unicode"
)

func RepoIDFromRemoteURL(remoteURL string) (string, error) {
	if isSCPStyleRemote(remoteURL) {
		parts := strings.SplitN(remoteURL, ":", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("invalid ssh repository url: %s", remoteURL)
		}
		userHost := strings.TrimSpace(parts[0])
		userHostParts := strings.SplitN(userHost, "@", 2)
		host := strings.ToLower(strings.TrimSpace(userHostParts[len(userHostParts)-1]))
		path := normalizeRemotePath(parts[1])
		if host == "" || path == "" {
			return "", fmt.Errorf("invalid ssh repository url: %s", remoteURL)
		}
		return host + "/" + path, nil
	}

	u, err := url.Parse(remoteURL)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("invalid repository url: %s", remoteURL)
	}

	host := strings.ToLower(u.Hostname())
	path := normalizeRemotePath(strings.TrimPrefix(u.Path, "/"))
	if strings.EqualFold(host, "dev.azure.com") {
		path = strings.Replace(path, "/_git/", "/", 1)
	}
	if path == "" {
		return "", fmt.Errorf("invalid repository url: %s", remoteURL)
	}

	return host + "/" + path, nil
}

func CheckoutPathFromRemoteURL(remoteURL string) (string, error) {
	repoID, err := RepoIDFromRemoteURL(remoteURL)
	if err != nil {
		return "", err
	}
	return safeRelativePath(repoID), nil
}

func SecretSourceFromRemoteURL(remoteURL string, target string) (string, error) {
	checkoutPath, err := CheckoutPathFromRemoteURL(remoteURL)
	if err != nil {
		return "", err
	}
	targetPath := safePathSegment(strings.TrimSpace(target))
	if targetPath == "" {
		return "", fmt.Errorf("invalid secret target: %s", target)
	}
	return filepath.ToSlash(filepath.Join(checkoutPath, targetPath+".sops")), nil
}

func normalizeRemotePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	return path
}

func isSCPStyleRemote(remoteURL string) bool {
	if strings.Contains(remoteURL, "://") || !strings.Contains(remoteURL, ":") {
		return false
	}
	left := strings.SplitN(remoteURL, ":", 2)[0]
	return strings.Contains(left, "@") && !strings.Contains(left, "/")
}

func safeRelativePath(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, part := range parts {
		parts[i] = safePathSegment(part)
	}
	return strings.Join(parts, "/")
}

func safePathSegment(segment string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range segment {
		if isSafePathRune(r) {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func isSafePathRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' || r == '_'
}
