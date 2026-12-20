// Package paste holds the paste handlers.
//
// Browsers use the form on / and get redirected to the paste page. Command-line
// clients post the same fields (curl -F file=@main.go) and get the paste URL as
// text, plus the owner secret in X-Paste-Owner for deleting it later.
package paste

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	paste_model "git.cu3rd.ru/cu3rd/paste/models/paste"
	"git.cu3rd.ru/cu3rd/paste/modules/highlight"
	"git.cu3rd.ru/cu3rd/paste/modules/setting"
	"git.cu3rd.ru/cu3rd/paste/services/context"
	paste_service "git.cu3rd.ru/cu3rd/paste/services/paste"

	"github.com/go-chi/chi/v5"
)

const (
	tplNew  = "paste/new"
	tplView = "paste/view"

	ownerCookie = "paste_owner"
	// the owner list on / shows this many recent pastes
	ownerListLimit = 50
	// larger text is offered as raw only: highlighting megabytes makes a page nobody reads
	maxHighlightSize = 1 << 20
	// room for the multipart framing and the small fields around the contents
	formOverhead = 64 << 10
	// text pasted into the form is kept in memory up to this size; larger
	// content is streamed to storage like a file upload
	inlineContentLimit = 10 << 20
)

// ownerSecret is the secret from the cookie, or from the "owner" field for clients without cookies.
func ownerSecret(ctx *context.Context) string {
	if c, err := ctx.Req.Cookie(ownerCookie); err == nil && c.Value != "" {
		return c.Value
	}
	return ctx.Req.PostFormValue("owner")
}

func setOwnerCookie(ctx *context.Context, secret string) {
	http.SetCookie(ctx.Resp, &http.Cookie{
		Name:     ownerCookie,
		Value:    secret,
		Path:     "/",
		MaxAge:   400 * 24 * 60 * 60, // the longest browsers keep
		HttpOnly: true,
		Secure:   setting.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

// wantsHTML tells a browser from curl and friends, which accept */* and get plain text.
func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func loadPaste(ctx *context.Context) *paste_model.Paste {
	p, err := paste_model.GetBySlug(ctx.Req.Context(), chi.URLParam(ctx.Req, "slug"))
	if err != nil {
		ctx.NotFoundOrServerError("GetBySlug", err)
		return nil
	}
	return p
}

// New renders the form and the visitor's recent pastes: GET /
func New(ctx *context.Context) {
	var pastes []*paste_model.Paste
	if c, err := ctx.Req.Cookie(ownerCookie); err == nil && c.Value != "" {
		if pastes, err = paste_model.ListByOwner(ctx.Req.Context(), paste_service.HashOwner(c.Value), ownerListLimit); err != nil {
			ctx.ServerError("ListByOwner", err)
			return
		}
	}
	ctx.Data["Pastes"] = pastes
	ctx.Data["Expiries"] = paste_model.Expiries
	ctx.Data["DefaultExpiry"] = paste_model.DefaultExpiry
	ctx.Data["MaxSize"] = setting.MaxSize
	ctx.Data["BaseURL"] = baseURL(ctx.Req)
	ctx.HTML(http.StatusOK, tplNew)
}

// Create stores a paste: POST /
func Create(ctx *context.Context) {
	in, err := readInput(ctx)
	if err != nil {
		var tooLarge *http.MaxBytesError
		var tooLargeErr paste_service.ErrTooLarge
		if errors.As(err, &tooLarge) || errors.As(err, &tooLargeErr) {
			ctx.PlainText(http.StatusRequestEntityTooLarge, paste_service.ErrTooLarge{Max: setting.MaxSize}.Error())
			return
		}
		ctx.PlainText(http.StatusBadRequest, "не удалось прочитать форму: "+err.Error())
		return
	}

	secret := ownerSecret(ctx)
	if secret == "" {
		secret = paste_service.NewOwnerSecret()
	}
	in.OwnerSecret = secret

	p, err := paste_service.Create(ctx.Req.Context(), in)
	var tooLarge paste_service.ErrTooLarge
	switch {
	case errors.As(err, &tooLarge):
		ctx.PlainText(http.StatusRequestEntityTooLarge, err.Error())
		return
	case err != nil:
		ctx.NotFoundOrServerError("Create", err)
		return
	}

	if wantsHTML(ctx.Req) {
		setOwnerCookie(ctx, secret)
		ctx.Redirect("/" + p.Slug)
		return
	}
	ctx.Resp.Header().Set("X-Paste-Owner", secret)
	ctx.PlainText(http.StatusCreated, baseURL(ctx.Req)+"/"+p.Slug+"\n")
}

// readInput reads the fields name, expires and owner, and the contents from
// the "file" upload or, when it is empty, the "content" text.
func readInput(ctx *context.Context) (in paste_service.Input, err error) {
	ctx.Req.Body = http.MaxBytesReader(ctx.Resp, ctx.Req.Body, setting.MaxSize+formOverhead)

	mr, err := ctx.Req.MultipartReader()
	if errors.Is(err, http.ErrNotMultipart) {
		if err := ctx.Req.ParseForm(); err != nil {
			return in, err
		}
		in.Name, in.Expiry = ctx.Req.PostForm.Get("name"), ctx.Req.PostForm.Get("expires")
		in.Data = []byte(ctx.Req.PostForm.Get("content"))
		return in, nil
	}
	if err != nil {
		return in, err
	}

	// Parts are streamed: the file goes to storage as it arrives, so a
	// multi-gigabyte upload never lives in memory. Only the fields and a
	// small text prefix are buffered.
	var fileStored, contentStored *paste_service.Stored
	var content []byte
	var fileName string
	stored := make([]*paste_service.Stored, 0, 2)
	defer func() {
		if err != nil {
			for _, st := range stored {
				paste_service.Discard(ctx.Req.Context(), st)
			}
		}
	}()

	fields := map[string]string{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return in, err
		}
		switch name := part.FormName(); name {
		case "file":
			if fileStored != nil {
				_ = part.Close()
				return in, errors.New("несколько файлов в одной форме")
			}
			fileName = part.FileName()
			fileStored, err = paste_service.Store(ctx.Req.Context(), part, -1)
			if errors.Is(err, paste_service.ErrEmpty) {
				// Browsers always send an empty file part when no file is chosen.
				fileStored, err = nil, nil
			} else if fileStored != nil {
				stored = append(stored, fileStored)
			}
		case "content":
			var b []byte
			b, err = io.ReadAll(io.LimitReader(part, inlineContentLimit+1))
			if err == nil && len(b) > inlineContentLimit {
				// Large text: keep the already-read prefix and stream the rest.
				contentStored, err = paste_service.Store(ctx.Req.Context(), io.MultiReader(bytes.NewReader(b), part), -1)
				if contentStored != nil {
					stored = append(stored, contentStored)
				}
			} else if err == nil {
				content = b
			}
		case "name", "expires", "owner":
			var v []byte
			v, err = io.ReadAll(io.LimitReader(part, 1024))
			fields[name] = string(v)
		}
		_ = part.Close()
		if err != nil {
			return in, err
		}
	}

	// ownerSecret reads the owner field through PostForm; the body is already consumed
	ctx.Req.PostForm = map[string][]string{}
	if v, ok := fields["owner"]; ok {
		ctx.Req.PostForm.Set("owner", v)
	}

	in.Name, in.Expiry = fields["name"], fields["expires"]
	if fileStored != nil {
		in.Stored = fileStored
		if contentStored != nil {
			paste_service.Discard(ctx.Req.Context(), contentStored)
		}
		if in.Name == "" {
			in.Name = fileName
		}
	} else if contentStored != nil {
		in.Stored = contentStored
	} else {
		in.Data = content
	}
	return in, nil
}

// View renders a paste: GET /{slug}
func View(ctx *context.Context) {
	p := loadPaste(ctx)
	if p == nil {
		return
	}
	ctx.Data["Title"] = paste_service.DownloadName(p)
	ctx.Data["Paste"] = p
	ctx.Data["IsOwner"] = paste_service.IsOwner(p, ownerSecret(ctx))
	ctx.Data["IsImage"] = paste_service.IsPreviewableImage(p)
	ctx.Data["URL"] = baseURL(ctx.Req) + "/" + p.Slug

	if p.IsText && p.Size <= maxHighlightSize {
		data, err := paste_service.ReadAll(ctx.Req.Context(), p)
		if err != nil {
			ctx.ServerError("ReadAll", err)
			return
		}
		code, err := highlight.Render(p.Language, string(data))
		if err != nil {
			ctx.ServerError("highlight", err)
			return
		}
		ctx.Data["Code"] = code
		ctx.Data["HighlightCSS"] = highlight.CSS()
	}
	ctx.HTML(http.StatusOK, tplView)
}

// Raw serves the contents inline where that is safe: GET /{slug}/raw
func Raw(ctx *context.Context) {
	p := loadPaste(ctx)
	if p == nil {
		return
	}
	switch {
	case p.IsText, paste_service.IsPreviewableImage(p):
		serve(ctx, p, "inline", p.ContentType)
	default:
		// HTML, SVG, PDF and the rest would run on this origin: always a download
		serve(ctx, p, "attachment", "application/octet-stream")
	}
}

// Download serves the contents as a file: GET /{slug}/download
func Download(ctx *context.Context) {
	p := loadPaste(ctx)
	if p == nil {
		return
	}
	contentType := "application/octet-stream"
	if p.IsText {
		contentType = p.ContentType
	}
	serve(ctx, p, "attachment", contentType)
}

func serve(ctx *context.Context, p *paste_model.Paste, disposition, contentType string) {
	r, err := paste_service.Open(ctx.Req.Context(), p)
	if err != nil {
		ctx.ServerError("Open", err)
		return
	}
	defer func() { _ = r.Close() }()

	h := ctx.Resp.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.FormatInt(p.Size, 10))
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": paste_service.DownloadName(p)}))
	// uploaded bytes never run as a page of this site
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=300")
	ctx.Resp.WriteHeader(http.StatusOK)
	_, _ = io.Copy(ctx.Resp, r)
}

// Delete removes a paste of its owner: POST /{slug}/delete
func Delete(ctx *context.Context) {
	p := loadPaste(ctx)
	if p == nil {
		return
	}
	if !paste_service.IsOwner(p, ownerSecret(ctx)) {
		ctx.PlainText(http.StatusForbidden, "удалить вставку может только автор")
		return
	}
	if err := paste_service.Delete(ctx.Req.Context(), p); err != nil {
		ctx.ServerError("Delete", err)
		return
	}
	switch {
	case ctx.IsHTMX() && ctx.FormString("from") == "list":
		// empty body: htmx removes the row
		ctx.Resp.WriteHeader(http.StatusOK)
	case ctx.IsHTMX() || wantsHTML(ctx.Req):
		ctx.Redirect("/")
	default:
		ctx.PlainText(http.StatusOK, fmt.Sprintf("удалено: %s\n", p.Slug))
	}
}
