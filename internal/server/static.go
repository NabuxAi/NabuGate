package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// staticSite serves the embedded web bundle (landing page, docs and console).
//
// It replaced a bare http.FileServer over the embed.FS, which sent no caching
// information at all: embedded files have no modification time, so there was
// no Last-Modified, and FileServer sets no ETag or Cache-Control. Every visit —
// a reload, a second tab, the next day — downloaded the whole bundle again.
//
//   - Files under assets/ carry a content hash in their name (Vite does that),
//     so a URL never changes meaning: they are cached for a year, immutable.
//   - Everything else — index.html above all, which names those hashed files —
//     must be re-checked on every load or a deploy would never reach a browser
//     that had the old one. It is sent no-cache with a strong ETag, so the
//     re-check is a 304 with no body when nothing changed.
//   - The build writes .br and .gz beside each text asset (web/compress-dist.mjs)
//     and the one the client accepts is served, so compression costs nothing at
//     request time and gets Brotli's better ratio, which the edge proxy does not
//     offer. A proxy leaves a response that is already encoded alone.
type staticSite struct {
	files map[string]*staticFile
}

type staticFile struct {
	body      []byte
	br, gz    []byte
	etag      string
	ctype     string
	immutable bool
}

// newStaticSite reads the bundle into memory once. It is small (well under a
// megabyte without the precompressed copies) and read on every page load, so
// holding it avoids re-reading the embed.FS and re-hashing on each request.
func newStaticSite(assets fs.FS) (*staticSite, error) {
	s := &staticSite{files: map[string]*staticFile{}}
	err := fs.WalkDir(assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(p, ".br") || strings.HasSuffix(p, ".gz") {
			return nil // attached to their original below
		}
		body, err := fs.ReadFile(assets, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		f := &staticFile{
			body:      body,
			etag:      `"` + hex.EncodeToString(sum[:12]) + `"`,
			ctype:     mime.TypeByExtension(path.Ext(p)),
			immutable: strings.HasPrefix(p, "assets/"),
		}
		if f.ctype == "" {
			f.ctype = http.DetectContentType(body)
		}
		f.br, _ = fs.ReadFile(assets, p+".br")
		f.gz, _ = fs.ReadFile(assets, p+".gz")
		s.files[p] = f
		return nil
	})
	if err != nil {
		return nil, err
	}
	shell := s.files["index.html"]
	if shell == nil {
		return nil, fs.ErrNotExist
	}
	// Every page is this one document, so the speculation rules (instant.go)
	// are written into it once, here, and reach every shell the server sends.
	// The build's compressed copies were made without them: gzip is redone,
	// and Brotli, which the standard library lacks, is dropped for this one
	// file of a few kilobytes.
	if body := withInstantPages(shell.body); !bytes.Equal(body, shell.body) {
		sum := sha256.Sum256(body)
		shell.body = body
		shell.etag = `"` + hex.EncodeToString(sum[:12]) + `"`
		shell.br, shell.gz = nil, nil
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(body)
		if zw.Close() == nil && buf.Len() < len(body) {
			shell.gz = buf.Bytes()
		}
	}
	return s, nil
}

// ServeHTTP serves the site at the root: the public pages, their files, and
// robots.txt and sitemap.xml.
//
// Every path used to be answered with the app shell and a 200, so a search
// engine found the same page at /sitemap.xml, at any typo and at every made-up
// URL, and reported them as soft 404s. Now only a public page or a console view
// is a 200; anything else is a 404 whose body is still the shell, so a person
// who mistypes a link still lands in the app.
func (s *staticSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")

	switch p {
	case "robots.txt":
		serveGenerated(w, r, "text/plain; charset=utf-8", robotsTxt(r))
		return
	case "sitemap.xml":
		serveGenerated(w, r, "application/xml; charset=utf-8", sitemapXML(r))
		return
	}

	defaultLang := "en"
	if strings.HasSuffix(strings.ToLower(originHost(publicBase(r))), ".ir") {
		defaultLang = "fa"
	}
	if pg, ok := publicPage(p, r.URL.Query(), defaultLang); ok {
		faOrigin, intlOrigin := siteOrigins(r)
		if target, ok := persianRedirect(r, pg, faOrigin, intlOrigin); ok {
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
		serveShell(w, r, http.StatusOK, renderShell(s.files["index.html"].body, pg, faOrigin, intlOrigin))
		return
	}
	if f := s.files[p]; f != nil {
		serveFile(w, r, f)
		return
	}
	// A hashed asset that does not exist is a stale page asking for a chunk
	// from a previous deploy. Answering it with index.html (the SPA fallback)
	// hands the browser HTML where it expects JavaScript, which fails with a
	// MIME error that says nothing useful; a plain 404 is honest.
	if strings.HasPrefix(p, "assets/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Robots-Tag", "noindex")
	if consoleViews[p] {
		serveFile(w, r, s.files["index.html"])
		return
	}
	serveShell(w, r, http.StatusNotFound, s.files["index.html"].body)
}

// console serves the same bundle under /admin/ and /panel/, where every path
// is a client-side route of the console: unknown paths are the shell with a
// 200, as before, and none of it is indexed.
func (s *staticSite) console() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		f := s.files[p]
		if f == nil {
			if strings.HasPrefix(p, "assets/") {
				http.NotFound(w, r)
				return
			}
			f = s.files["index.html"]
		}
		if f == s.files["index.html"] {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		serveFile(w, r, f)
	})
}

// serveShell sends a rendered (or 404) copy of the app shell. It is a few
// kilobytes and differs per URL and host, so it is compressed on the fly
// rather than precompressed, and keeps no-cache with an ETag of its own.
func serveShell(w http.ResponseWriter, r *http.Request, status int, body []byte) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Add("Vary", "Accept-Encoding")
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	if status == http.StatusOK {
		h.Set("ETag", etag)
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if acceptsEncoding(r.Header.Get("Accept-Encoding"), "gzip") {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write(body)
		_ = zw.Close()
		body = buf.Bytes()
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// etagMatches reports whether an If-None-Match header names etag.
func etagMatches(header, etag string) bool {
	for _, v := range strings.Split(header, ",") {
		v = strings.TrimPrefix(strings.TrimSpace(v), "W/")
		if v == etag || v == "*" {
			return true
		}
	}
	return false
}

// serveGenerated sends robots.txt or sitemap.xml. They depend on the host, so
// they are built per request; an hour of caching is plenty for crawlers.
func serveGenerated(w http.ResponseWriter, r *http.Request, ctype, body string) {
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", "public, max-age=3600")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body)
	}
}

// serveFile sends one file of the bundle with its cache policy and, where the
// build made them, its precompressed copy.
func serveFile(w http.ResponseWriter, r *http.Request, f *staticFile) {
	h := w.Header()
	h.Set("Content-Type", f.ctype)
	if f.immutable {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}

	body, etag := f.body, f.etag
	if f.br != nil || f.gz != nil {
		h.Add("Vary", "Accept-Encoding")
		switch ae := r.Header.Get("Accept-Encoding"); {
		case f.br != nil && acceptsEncoding(ae, "br"):
			body, etag = f.br, strings.TrimSuffix(f.etag, `"`)+`-br"`
			h.Set("Content-Encoding", "br")
		case f.gz != nil && acceptsEncoding(ae, "gzip"):
			body, etag = f.gz, strings.TrimSuffix(f.etag, `"`)+`-gz"`
			h.Set("Content-Encoding", "gzip")
		}
	}
	// ServeContent answers If-None-Match with a 304, and HEAD and Range
	// requests, from the ETag set here.
	h.Set("ETag", etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// acceptsEncoding reports whether an Accept-Encoding header allows coding,
// honouring an explicit q=0 refusal.
func acceptsEncoding(header, coding string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		q := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
		return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
	}
	return false
}
