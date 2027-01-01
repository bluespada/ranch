package input

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ParsePasteFiles reads the paths a terminal paste payload names. A payload
// from a file manager or a dropped file is one path or a file:// URI per line.
// Anything else is text and yields no files.
func ParsePasteFiles(text string) []PasteFile {
	lines := strings.Split(text, "\n")
	var files []PasteFile
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		path, ok := pastePath(line)
		if !ok {
			return nil
		}
		files = append(files, PasteFile{Path: path, MIME: pasteMIME(path)})
	}
	return files
}

// pastePath reports the filesystem path one payload line names. A payload that
// mixes file lines with other text yields false so the whole payload stays
// text.
func pastePath(line string) (string, bool) {
	if unquoted, ok := unquotePasteLine(line); ok {
		line = unquoted
	}
	if rest, ok := strings.CutPrefix(line, "file://"); ok {
		if rest != "" && !strings.HasPrefix(rest, "/") {
			host, path, hasPath := strings.Cut(rest, "/")
			if !hasPath || host != "localhost" {
				return "", false
			}
			rest = "/" + path
		}
		decoded, err := url.PathUnescape(rest)
		if err != nil || decoded == "" {
			return "", false
		}
		return decoded, true
	}
	if strings.ContainsAny(line, " \t") || !filepath.IsAbs(line) {
		return "", false
	}
	if _, err := os.Stat(line); err != nil {
		return "", false
	}
	return line, true
}

// unquotePasteLine strips the shell quoting a terminal adds around a dropped
// path, and unescapes backslash-escaped spaces.
func unquotePasteLine(line string) (string, bool) {
	if len(line) >= 2 && line[0] == '\'' && line[len(line)-1] == '\'' {
		return line[1 : len(line)-1], true
	}
	if len(line) >= 2 && line[0] == '"' && line[len(line)-1] == '"' {
		inner := line[1 : len(line)-1]
		return strings.ReplaceAll(inner, "\\ ", " "), true
	}
	if strings.HasPrefix(line, "/") && strings.Contains(line, "\\ ") {
		return strings.ReplaceAll(line, "\\ ", " "), true
	}
	return line, false
}

// pasteMIME reports the media type guessed from the path extension.
func pasteMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".pdf":
		return "application/pdf"
	case ".txt", ".md":
		return "text/plain"
	default:
		return "application/octet-stream"
	}
}
