package frontend

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// spaHandler serves the SPA in root: static assets with precompressed variants, and index.html for every other path
func spaHandler(root fs.FS) (http.Handler, error) {
	index, err := fs.ReadFile(root, "index.html")
	if err != nil {
		return nil, ErrFrontendNotIncluded
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Anyone can ask for these files, so a client that never reads its answer must not hold the connection open for good
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute))

		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")

		// Unknown API paths must not fall back to the SPA shell
		if strings.HasPrefix(p, "api/") || p == "api" || strings.HasPrefix(p, "hooks/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":"not_found","message":"Not found"}`)
			return
		}

		if p != "" && p != "index.html" {
			if serveAsset(w, r, root, p) {
				return
			}
		}

		// Everything else is a client-side route
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(index)
	}), nil
}

func serveAsset(w http.ResponseWriter, r *http.Request, root fs.FS, p string) bool {
	info, err := fs.Stat(root, p)
	if err != nil || info.IsDir() {
		return false
	}

	// Hashed build output never changes, everything else is revalidated
	if strings.HasPrefix(p, "_app/immutable/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	if ct := mime.TypeByExtension(path.Ext(p)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Add("Vary", "Accept-Encoding")

	// Prefer the precompressed sidecars SvelteKit generates
	name := p
	for _, enc := range acceptedCodings(r.Header.Values("Accept-Encoding")) {
		if _, err := fs.Stat(root, p+enc.ext); err == nil {
			w.Header().Set("Content-Encoding", enc.name)
			name = p + enc.ext
			break
		}
	}

	// Copying from the open file keeps only a small buffer per request, while reading the file first would hold all of it until a slow client took it
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	_, _ = io.Copy(w, f)
	return true
}
