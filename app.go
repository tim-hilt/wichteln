package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed web
var webFS embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{"asset": asset}).ParseFS(webFS, "web/templates/*.html"))

// asset returns the URL of a file in web/static with a fingerprint of its
// content, so browsers fetch it anew whenever it changes.
func asset(name string) (string, error) {
	content, err := fs.ReadFile(webFS, "web/static/"+name)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	return "/static/" + name + "?v=" + hex.EncodeToString(sum[:8]), nil
}

type app struct {
	store   *Store
	mailer  Mailer
	baseURL string
	random  io.Reader
}

// NewApp wires the application and returns its root handler. Everything
// environment-specific is injected: where data lives, how email is sent, the
// public base URL for links, and the randomness source for hashes and draws.
func NewApp(dataDir string, mailer Mailer, baseURL string, random io.Reader) http.Handler {
	store, err := NewStore(dataDir)
	if err != nil {
		panic(fmt.Sprintf("cannot open data directory %q: %v", dataDir, err))
	}
	a := &app{store, mailer, baseURL, random}
	static, _ := fs.Sub(webFS, "web/static")
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /{$}", a.welcome)
	mux.HandleFunc("POST /new", a.createSessionLink)
	mux.HandleFunc("POST /open-session", a.open("/session/", store.Load))
	mux.HandleFunc("POST /open-link", a.open("/", store.LoadByPersonalLink))
	mux.HandleFunc("POST /open-join", a.open("/join/", store.LoadByJoinLink))
	mux.HandleFunc("GET /session/{hash}", a.session)
	mux.HandleFunc("POST /session/{hash}", a.submitSession)
	mux.HandleFunc("POST /session/{hash}/names", a.saveNames)
	mux.HandleFunc("POST /session/{hash}/resend", a.resendLink)
	mux.HandleFunc("POST /session/{hash}/release", a.releaseParticipant)
	mux.HandleFunc("GET /join/{hash}", a.joinPage)
	mux.HandleFunc("POST /join/{hash}", a.submitJoin)
	mux.HandleFunc("GET /participant-row", a.participantRow)
	mux.HandleFunc("GET /{hash}", a.personal)
	mux.HandleFunc("POST /{hash}", a.submitPersonal)
	return mux
}

func (a *app) welcome(w http.ResponseWriter, r *http.Request) {
	renderWelcome(w, r, http.StatusOK, "")
}

// openForm is one form of the welcome page that opens a pasted link. ID is
// its route without the slash; Label and Placeholder are message keys.
type openForm struct {
	ID, Label, Placeholder string
	Input, Error           string
}

// renderWelcome shows the welcome page. A non-empty failedRoute (e.g.
// "/open-link") marks that form's pasted input as not found and keeps it.
func renderWelcome(w http.ResponseWriter, r *http.Request, status int, failedRoute string) {
	t := messagesFor(r)
	forms := []openForm{
		{ID: "open-session", Label: "open_session", Placeholder: "session_hash"},
		{ID: "open-link", Label: "open_link", Placeholder: "link_hash"},
		{ID: "open-join", Label: "open_join", Placeholder: "join_hash"},
	}
	for i := range forms {
		if "/"+forms[i].ID == failedRoute {
			forms[i].Input, forms[i].Error = r.PostFormValue("hash"), t["not_found"]
		}
	}
	render(w, status, "welcome.html", map[string]any{"T": t, "Forms": forms})
}

func render(w http.ResponseWriter, status int, name string, data any) {
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		internalError(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

func internalError(w http.ResponseWriter) {
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// renderNotFound shows the 404 page for an unknown Personal or Join link.
func renderNotFound(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusNotFound, "not_found.html", map[string]any{"T": messagesFor(r)})
}

// hashFrom extracts the hash from what a user pasted: either a bare hash or a
// full link (query, fragment and trailing slash are ignored).
func hashFrom(input string) string {
	input, _, _ = strings.Cut(strings.TrimSpace(input), "#")
	input, _, _ = strings.Cut(input, "?")
	input = strings.TrimRight(input, "/")
	return input[strings.LastIndex(input, "/")+1:]
}

// open returns a handler that extracts the pasted hash and, if load finds it,
// redirects to prefix+hash. An unknown hash re-renders the welcome page with
// an error and the input kept; nothing is ever created.
func (a *app) open(prefix string, load func(hash string) (Session, bool, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash := hashFrom(r.PostFormValue("hash"))
		_, ok, err := load(hash)
		switch {
		case err != nil:
			internalError(w)
		case !ok:
			renderWelcome(w, r, http.StatusNotFound, r.URL.Path)
		default:
			http.Redirect(w, r, prefix+hash, http.StatusSeeOther)
		}
	}
}
