package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"warpstash/internal/config"
	"warpstash/internal/database"
	"warpstash/internal/gc"
	"warpstash/internal/storage"
	"warpstash/internal/util"
)

// ServeHandler handles public file streaming, range requests, and bot-shielded burn-on-read delivery.
type ServeHandler struct {
	cfg      *config.Config
	db       *database.DB
	storage  storage.StorageEngine
	cleaner  *gc.Cleaner
	logger   *slog.Logger
	staticFS fs.FS
}

// NewServeHandler creates a ServeHandler instance.
func NewServeHandler(cfg *config.Config, db *database.DB, store storage.StorageEngine, cleaner *gc.Cleaner, l *slog.Logger, staticFS fs.FS) *ServeHandler {
	return &ServeHandler{
		cfg:      cfg,
		db:       db,
		storage:  store,
		cleaner:  cleaner,
		logger:   l,
		staticFS: staticFS,
	}
}

// HandleServe processes GET /f/{file} requests.
func (h *ServeHandler) HandleServe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rawParam := chi.URLParam(r, "file")
	if rawParam == "" {
		http.NotFound(w, r)
		return
	}

	// Extract ID by removing extension if present (e.g. "k8X2mP9z.png" -> "k8X2mP9z")
	ext := filepath.Ext(rawParam)
	id := strings.TrimSuffix(rawParam, ext)

	// Fetch file metadata from DB
	file, err := h.db.GetFile(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Check if this was a burn-after-reading file that has already been consumed
			isBurned, checkErr := h.db.IsBurnedFile(ctx, id)
			if checkErr == nil && isBurned {
				h.renderBurnDestroyed(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		h.logger.Error("error querying file metadata", "id", id, "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	// Password-protected files only open for a POST form field or an X-Password header.
	if file.PasswordHash != "" && !h.unlocked(w, r, file) {
		h.denyLocked(w, r)
		return
	}

	// Handle Burn-After-Reading files
	if file.IsBurnOnRead {
		h.handleBurnServe(w, r, file)
		return
	}

	// Handle Standard Temporary files
	h.handleStandardServe(w, r, file)
}

// HandleMeta serves GET /api/files/{id}: public details the SPA shows on the burn page. It never claims a file.
func (h *ServeHandler) HandleMeta(w http.ResponseWriter, r *http.Request) {
	param := chi.URLParam(r, "id")
	id := strings.TrimSuffix(param, filepath.Ext(param)) // accept "abc.pdf" like /f/ does
	file, err := h.db.GetFile(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		status := http.StatusNotFound
		if burned, _ := h.db.IsBurnedFile(r.Context(), id); burned {
			status = http.StatusGone
		}
		serveErrorPage(w, r, nil, status)
		return
	}
	if err != nil {
		h.logger.Error("error querying file metadata", "id", id, "error", err)
		serveErrorPage(w, r, nil, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	meta := map[string]any{
		"id":         file.ID,
		"burn":       file.IsBurnOnRead,
		"password":   file.PasswordHash != "",
		"expires_at": file.ExpiresAt,
	}
	if file.IsBurnOnRead {
		meta["downloads_left"] = file.MaxDownloads - file.DownloadCount
	}
	// A locked file's name and size are as private as its content: they come back from HandleVerify instead.
	if file.PasswordHash == "" {
		meta["name"] = file.OriginalName
		meta["size"] = file.SizeBytes
	}
	_ = json.NewEncoder(w).Encode(meta)
}

// HandleStats serves POST /api/files/stats: download counts for the files whose delete tokens the caller holds.
func (h *ServeHandler) HandleStats(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
	}
	// 50 is the size of the web UI's history.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil || len(body.Tokens) > 50 {
		http.Error(w, "send up to 50 tokens", http.StatusBadRequest)
		return
	}
	stats, err := h.db.GetStatsByDeleteTokens(r.Context(), body.Tokens)
	if err != nil {
		h.logger.Error("error querying file stats", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(stats)
}

// HandleVerify serves POST /api/files/{id}/verify: checks a password without claiming the file, so the
// SPA can reject a wrong one before submitting the real (possibly burning) download.
// shortcut: no per-file attempt limit beyond the per-IP rate limiter, upgrade if guessing becomes a concern.
func (h *ServeHandler) HandleVerify(w http.ResponseWriter, r *http.Request) {
	param := chi.URLParam(r, "id")
	id := strings.TrimSuffix(param, filepath.Ext(param))
	file, err := h.db.GetFile(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		status := http.StatusNotFound
		if burned, _ := h.db.IsBurnedFile(r.Context(), id); burned {
			status = http.StatusGone
		}
		serveErrorPage(w, r, nil, status)
		return
	}
	if err != nil {
		serveErrorPage(w, r, nil, http.StatusInternalServerError)
		return
	}

	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	if file.PasswordHash != "" && !checkPassword(file.PasswordHash, body.Password) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Wrong password"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"name": file.OriginalName, "size": file.SizeBytes})
}

// unlocked reports whether the request carries the file's password: an X-Password header, or a POSTed form field.
func (h *ServeHandler) unlocked(w http.ResponseWriter, r *http.Request, file *database.FileRecord) bool {
	pw := r.Header.Get("X-Password")
	if pw == "" && r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		pw = r.PostFormValue("password")
	}
	return pw != "" && checkPassword(file.PasswordHash, pw)
}

// denyLocked answers a request that didn't unlock a protected file: browsers (and link-preview bots) get the
// SPA, which asks for the password; everything else gets a 401. Nothing about the file leaves the server.
func (h *ServeHandler) denyLocked(w http.ResponseWriter, r *http.Request) {
	tried := r.Method == http.MethodPost || r.Header.Get("X-Password") != ""
	if !tried && !isCLICaller(r) && serveIndex(w, h.staticFS, http.StatusOK) {
		return
	}
	msg := "password required: send it in an X-Password header"
	if tried {
		msg = "wrong password"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = fmt.Fprintf(w, "401 Unauthorized: %s\n", msg)
}

// handleBurnServe manages the bot-shield interstitial and atomic single-use streaming.
func (h *ServeHandler) handleBurnServe(w http.ResponseWriter, r *http.Request, file *database.FileRecord) {
	ctx := r.Context()

	// HEAD requests should never claim or burn a one-time file
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		return
	}

	isCLI := isCLICaller(r)
	hasBurnHeader := strings.EqualFold(r.Header.Get("X-Burn"), "true")
	hasRawQuery := r.URL.Query().Get("raw") == "1" || r.URL.Query().Get("burn") == "1"

	// 1. Bot Shield Interstitial: If requested by browser without explicit confirmation,
	// render confirmation UI so chat crawlers (Discord, Slack, Twitter) do not destroy the link!
	if !isCLI && !hasBurnHeader && !hasRawQuery {
		h.renderBurnConfirmation(w, file)
		return
	}

	// 2. Open before claiming: the claim that takes the last download unlinks the file, and an
	// earlier one that is already holding it open can still finish.
	// shortcut: Windows can't unlink an open file, upgrade the cleaner to retry if a Windows host reports it.
	rc, info, err := h.storage.Open(file.StoragePath)
	if err != nil {
		// a concurrent request took the last download and shredded the file
		if burned, _ := h.db.IsBurnedFile(ctx, file.ID); burned {
			h.renderBurnDestroyed(w, r)
			return
		}
		h.logger.Error("failed to open burn file on disk", "id", file.ID, "path", file.StoragePath, "error", err)
		http.NotFound(w, r)
		return
	}
	defer rc.Close()

	// 3. Confirmed Claim: Atomic race-condition-proof claim query
	claimed, err := h.db.AtomicClaimBurnFile(ctx, file.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.renderBurnDestroyed(w, r)
			return
		}
		h.logger.Error("failed to claim burn file", "id", file.ID, "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	// The last download shreds the file, even if the stream breaks halfway.
	if claimed.DeletedAt != nil {
		defer func() {
			_ = rc.Close() // close first: Windows ERROR_SHARING_VIOLATION
			h.cleaner.EnqueueImmediate(claimed.ID, claimed.StoragePath, claimed.SizeBytes)
			h.logger.Info("burn file dispatched to shredder", "id", claimed.ID)
		}()
	}

	// Apply defensive headers: burn files must download as attachments
	w.Header().Set("Content-Type", claimed.MimeType)
	w.Header().Set("Content-Disposition", util.ContentDispositionHeader(claimed.MimeType, claimed.OriginalName, false))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox allow-downloads")

	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

// handleStandardServe handles regular file streaming with HTTP Range support.
func (h *ServeHandler) handleStandardServe(w http.ResponseWriter, r *http.Request, file *database.FileRecord) {
	rc, _, err := h.storage.Open(file.StoragePath)
	if err != nil {
		h.logger.Error("failed to open file on disk", "id", file.ID, "path", file.StoragePath, "error", err)
		http.NotFound(w, r)
		return
	}
	defer rc.Close()

	isInline := (r.URL.Query().Get("inline") == "1" || r.URL.Query().Get("view") == "1") && file.PasswordHash == ""

	// Security and Cache headers
	w.Header().Set("Content-Type", file.MimeType)
	w.Header().Set("Content-Disposition", util.ContentDispositionHeader(file.MimeType, file.OriginalName, isInline))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	if isInline {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; img-src 'self'; style-src 'unsafe-inline'; sandbox allow-downloads")
		w.Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox allow-downloads")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
	}

	// Native HTTP Range, 206 Partial Content, and seek support
	http.ServeContent(w, r, file.OriginalName, file.CreatedAt, rc)

	// Increment download count only for full downloads (never on Range chunks or HEAD)
	if r.Header.Get("Range") == "" && r.Method != http.MethodHead {
		_ = h.db.IncrementDownloadCount(r.Context(), file.ID)
	}
}

// renderBurnConfirmation shows the SPA's burn interstitial, so chat crawlers that follow the link don't destroy it.
func (h *ServeHandler) renderBurnConfirmation(w http.ResponseWriter, file *database.FileRecord) {
	if serveIndex(w, h.staticFS, http.StatusOK) { // the SPA fetches the details from /api/files/{id}
		return
	}

	downloadURL := fmt.Sprintf("/f/%s%s?raw=1", file.ID, file.Extension)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	// Fallback UI when staticFS is not configured (e.g. unit test mode)
	fallbackHTML := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en" class="dark">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>🔥 Burn-After-Reading: %s — WarpStash</title>
  <style>
    :root {
      --bg: #090a0f;
      --card: #12141c;
      --border: #232738;
      --text: #f0f2f8;
      --text-muted: #8b92a5;
      --accent: #ef4444;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; font-family: system-ui, sans-serif; }
    body {
      background-color: var(--bg);
      color: var(--text);
      display: flex;
      align-items: center;
      justify-content: center;
      min-height: 100vh;
      padding: 1.5rem;
    }
    .card {
      background: var(--card);
      border: 1px solid var(--border);
      border-radius: 1rem;
      padding: 2rem;
      max-width: 440px;
      width: 100%%;
      text-align: center;
    }
    h1 { font-size: 1.25rem; font-weight: 700; margin-bottom: 0.75rem; }
    .filename {
      background: #181b26;
      border: 1px solid var(--border);
      padding: 0.5rem 0.75rem;
      border-radius: 0.5rem;
      font-family: monospace;
      font-size: 0.9rem;
      margin: 1rem 0;
      word-break: break-all;
    }
    .meta { color: var(--text-muted); font-size: 0.85rem; margin-bottom: 1rem; }
    .warning {
      color: #fca5a5;
      background: rgba(239, 68, 68, 0.1);
      border: 1px solid rgba(239, 68, 68, 0.2);
      border-radius: 0.5rem;
      padding: 0.75rem;
      font-size: 0.8rem;
      line-height: 1.4;
      margin-bottom: 1.5rem;
    }
    .btn {
      display: block;
      width: 100%%;
      padding: 0.75rem 1rem;
      background: var(--accent);
      color: white;
      text-decoration: none;
      font-weight: 600;
      border-radius: 0.5rem;
      font-size: 0.95rem;
    }
  </style>
</head>
<body>
  <div class="card">
    <div style="font-size: 2.5rem; margin-bottom: 0.5rem;">🔥</div>
    <h1>Burn-After-Reading File</h1>
    <div class="filename">%s</div>
    <div class="meta">Size: %s &bull; One-Time Delivery</div>
    <div class="warning">
      ⚠️ <strong>Warning:</strong> This file will be downloaded and permanently destroyed from the server immediately upon viewing.
    </div>
    <a href="%s" class="btn">Reveal & Download File</a>
  </div>
</body>
</html>`,
		html.EscapeString(file.OriginalName),
		html.EscapeString(file.OriginalName),
		util.FormatBytes(file.SizeBytes),
		downloadURL,
	)

	_, _ = w.Write([]byte(fallbackHTML))
}

// renderBurnDestroyed outputs a 410 Gone response indicating the burn-after-reading file was consumed.
func (h *ServeHandler) renderBurnDestroyed(w http.ResponseWriter, r *http.Request) {
	accept := r.Header.Get("Accept")
	if isCLICaller(r) || (!strings.Contains(accept, "text/html") && strings.Contains(accept, "application/json")) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte("410 Gone: This file was configured to burn after reading and has already been downloaded or destroyed.\n"))
		return
	}

	if serveIndex(w, h.staticFS, http.StatusGone) {
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusGone)
	// Fallback UI
	fallbackHTML := `<!DOCTYPE html>
<html lang="en" class="dark">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>410 Gone — WarpStash</title>
  <style>
    body {
      background-color: #090a0f;
      color: #f0f2f8;
      display: flex;
      align-items: center;
      justify-content: center;
      min-height: 100vh;
      font-family: system-ui, sans-serif;
      margin: 0;
    }
    .card {
      background: #12141c;
      border: 1px solid #232738;
      border-radius: 1rem;
      padding: 2rem;
      max-width: 440px;
      text-align: center;
    }
    .btn {
      display: inline-block;
      margin-top: 1rem;
      padding: 0.6rem 1.25rem;
      background: #1e2230;
      color: #f0f2f8;
      text-decoration: none;
      border-radius: 0.5rem;
    }
  </style>
</head>
<body>
  <div class="card">
    <div style="font-size: 2.5rem; margin-bottom: 0.5rem;">💨</div>
    <h1 style="font-size: 1.25rem; margin-bottom: 0.5rem;">File Burned &amp; Shredded</h1>
    <p style="color: #8b92a5; font-size: 0.9rem; line-height: 1.4;">
      This file was configured with <strong>Burn-After-Reading</strong> and has already been downloaded or destroyed from the server.
    </p>
    <a href="/" class="btn">Upload a new file</a>
  </div>
</body>
</html>`
	_, _ = w.Write([]byte(fallbackHTML))
}
