package api

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
)

func cacheable(pattern string) bool {
	switch pattern {
	case "/api/v1/projects", "/api/v1/projects/{slug}", "/api/v1/projects/{slug}/progress", "/api/v1/activity":
		return true
	}
	return false
}

func finish(w http.ResponseWriter, r *http.Request, p *response, id string) int {
	header := w.Header()
	maps.Copy(header, p.header)
	header.Set("X-Request-ID", id)
	header.Set("Cache-Control", "no-store")
	header.Del("ETag")
	status := p.status
	if status == http.StatusOK && cacheable(p.route) && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		etag := fmt.Sprintf(`"v1-%x"`, sha256.Sum256(p.body.Bytes()))
		header.Set("Cache-Control", "public, max-age=60")
		header.Set("ETag", etag)
		if matchesETag(r.Header.Values("If-None-Match"), etag) {
			status = http.StatusNotModified
			header.Del("Content-Type")
			header.Del("Content-Length")
		}
	}
	if status != http.StatusNotModified {
		header.Set("Content-Length", strconv.Itoa(p.body.Len()))
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead && status != http.StatusNotModified {
		_, _ = w.Write(p.body.Bytes())
	}
	return status
}

func matchesETag(fields []string, etag string) bool {
	matches := func(token string) bool {
		token = strings.Trim(token, " \t")
		return token == "*" || strings.TrimPrefix(token, "W/") == etag
	}
	for _, field := range fields {
		start, quoted := 0, false
		for i, c := range field {
			switch {
			case c == '"':
				quoted = !quoted
			case c == ',' && !quoted:
				if matches(field[start:i]) {
					return true
				}
				start = i + 1
			}
		}
		if matches(field[start:]) {
			return true
		}
	}
	return false
}
