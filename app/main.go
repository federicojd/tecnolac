package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

//go:embed web/page.html
var page string

//go:embed web/editor.js
var editorJS string

type Note struct{ Path, Name, Group string }
type Version struct{ ID, Label string }
type View struct {
	Visual                                                bool
	VisualBlocks                                          []VisualBlock
	CanVisual                                             bool
	Notes                                                 []Note
	Path, Title, Content, Revision, Token, Query, Message string
	HTML                                                  template.HTML
	Editing                                               bool
	Versions                                              []Version
	Templates                                             []Note
}
type App struct {
	root  *os.Root
	token string
	mu    sync.Mutex
	tmpl  *template.Template
}

var wiki = regexp.MustCompile(`\[\[([^\]\n]+)\]\]`)
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func valid(p string) bool {
	return p != "" && fs.ValidPath(p) && strings.HasSuffix(p, ".md") && !strings.HasPrefix(p, ".") && !strings.Contains(p, "/.")
}
func (a *App) notes() ([]Note, error) {
	var ns []Note
	err := fs.WalkDir(a.root.FS(), ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if p != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || !valid(p) {
			return nil
		}
		group := path.Dir(p)
		if group == "." {
			group = "General"
		}
		ns = append(ns, Note{p, strings.TrimSuffix(d.Name(), ".md"), group})
		return nil
	})
	sort.Slice(ns, func(i, j int) bool { return ns[i].Path < ns[j].Path })
	return ns, err
}
func (a *App) render(content string, notes []Note) template.HTML {
	content = wiki.ReplaceAllStringFunc(content, func(s string) string {
		bits := strings.SplitN(s[2:len(s)-2], "|", 2)
		name := bits[0]
		label := name
		if len(bits) > 1 {
			label = bits[1]
		}
		for _, n := range notes {
			if n.Name == name || strings.TrimSuffix(n.Path, ".md") == name {
				return "[" + strings.NewReplacer("[", "\\[", "]", "\\]").Replace(label) + "](/note?p=" + url.QueryEscape(n.Path) + ")"
			}
		}
		return label
	})
	var b bytes.Buffer
	_ = markdown.Convert([]byte(content), &b)
	return template.HTML(b.String())
}
func (a *App) versions(p string) []Version {
	var vs []Version
	dir := ".history/" + digest([]byte(p))
	entries, _ := fs.ReadDir(a.root.FS(), dir)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			vs = append(vs, Version{e.Name(), strings.TrimSuffix(e.Name(), ".md")})
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].ID > vs[j].ID })
	return vs
}
func (a *App) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/editor.js" && r.Method == "GET" {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write([]byte(editorJS))
		return
	}
	if r.Method == "POST" {
		a.mutate(w, r)
		return
	}
	if r.Method != "GET" {
		http.Error(w, "Método no permitido", 405)
		return
	}
	if r.URL.Path != "/" && r.URL.Path != "/note" && r.URL.Path != "/new" {
		http.NotFound(w, r)
		return
	}
	ns, err := a.notes()
	if err != nil {
		http.Error(w, "No se pudo leer la carpeta de notas", 500)
		return
	}
	v := View{Notes: ns, Token: a.token, Query: r.URL.Query().Get("q"), Message: r.URL.Query().Get("message")}
	for _, n := range ns {
		if n.Group == "Plantillas" {
			v.Templates = append(v.Templates, n)
		}
	}
	if v.Query != "" {
		var filtered []Note
		for _, n := range ns {
			b, _ := a.root.ReadFile(n.Path)
			if strings.Contains(strings.ToLower(n.Name+" "+string(b)), strings.ToLower(v.Query)) {
				filtered = append(filtered, n)
			}
		}
		v.Notes = filtered
	}
	if r.URL.Path == "/new" {
		v.Title = "Nueva nota"
		v.Editing = true
	} else {
		p := r.URL.Query().Get("p")
		if p == "" {
			p = "Inicio.md"
		}
		if !valid(p) {
			http.Error(w, "Ruta inválida", 400)
			return
		}
		b, e := a.root.ReadFile(p)
		if e != nil {
			http.Error(w, "No se encontró la nota", 404)
			return
		}
		v.Path = p
		v.Title = strings.TrimSuffix(path.Base(p), ".md")
		v.Revision = digest(b)
		v.Versions = a.versions(p)
		if version := r.URL.Query().Get("version"); version != "" {
			if path.Base(version) != version || !strings.HasSuffix(version, ".md") {
				http.Error(w, "Versión inválida", 400)
				return
			}
			b, e = a.root.ReadFile(".history/" + digest([]byte(p)) + "/" + version)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			v.Editing = true
			v.Message = "Versión anterior cargada. Revisala y guardá para recuperarla; la versión actual también se conservará."
		} else {
			v.Editing = r.URL.Query().Get("edit") == "1"
		}
		v.Content = string(b)
		v.HTML = a.render(v.Content, ns)
		v.CanVisual = strings.HasPrefix(p, "01 - Areas/")
		if v.CanVisual && r.URL.Query().Get("mode") != "read" && r.URL.Query().Get("version") == "" {
			v.Editing = true
		}
		v.Visual = v.Editing && v.CanVisual && r.URL.Query().Get("mode") != "markdown" && r.URL.Query().Get("version") == ""
		if v.Visual {
			v.VisualBlocks = a.visual(v.Content, ns)
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.Execute(w, v); err != nil {
		log.Print(err)
	}
}
func (a *App) mutate(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/save" && r.URL.Path != "/new" {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Contenido inválido o demasiado grande (máximo 2 MB)", 400)
		return
	}
	if r.FormValue("token") != a.token {
		http.Error(w, "Sesión inválida. Volvé a abrir la página.", 403)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p := r.FormValue("p")
	content := []byte(r.FormValue("content"))
	if !valid(p) {
		http.Error(w, "Usá una ruta relativa que termine en .md, sin carpetas ocultas ni ..", 400)
		return
	}
	old, err := a.root.ReadFile(p)
	if r.URL.Path == "/new" {
		if err == nil {
			http.Error(w, "Ya existe una nota con ese nombre. Volvé atrás y elegí otro.", 409)
			return
		}
		if !os.IsNotExist(err) {
			http.Error(w, "No se pudo comprobar la ubicación", 400)
			return
		}
		if t := r.FormValue("template"); t != "" {
			if !valid(t) || !strings.HasPrefix(t, "Plantillas/") {
				http.Error(w, "Plantilla inválida", 400)
				return
			}
			content, err = a.root.ReadFile(t)
			if err != nil {
				http.Error(w, "No se pudo leer la plantilla", 400)
				return
			}
		}
	} else {
		if err != nil {
			http.Error(w, "No se encontró la nota", 404)
			return
		}
		if digest(old) != r.FormValue("revision") {
			http.Error(w, "La nota cambió desde que la abriste. Copiá tu texto antes de recargar y compará ambas versiones. No se guardaron cambios.", 409)
			return
		}
		if r.FormValue("mode") == "visual" {
			if !strings.HasPrefix(p, "01 - Areas/") {
				http.Error(w, "Este documento no es un cuestionario", 400)
				return
			}
			source := string(old)
			if values, ok := r.PostForm["visual_source"]; ok {
				if len(values) != 1 {
					http.Error(w, "Formulario inválido", 400)
					return
				}
				source = values[0]
			}
			updated, e := a.applyVisual(source, r.PostForm)
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			content = []byte(updated)
		}
		if bytes.Equal(old, content) {
			a.saved(w, r, p, content)
			return
		}
		dir := ".history/" + digest([]byte(p))
		if err = a.root.MkdirAll(dir, 0700); err == nil {
			err = a.root.WriteFile(dir+"/"+time.Now().UTC().Format("2006-01-02_15-04-05.000000000")+".md", old, 0600)
		}
		if err != nil {
			http.Error(w, "No se pudo conservar la versión anterior. No se guardaron cambios.", 500)
			return
		}
	}
	if err = a.root.MkdirAll(path.Dir(p), 0755); err != nil {
		http.Error(w, "No se pudo crear la carpeta", 500)
		return
	}
	temp := p + "." + a.token[:12] + ".tmp"
	if err = a.root.WriteFile(temp, content, 0600); err == nil {
		err = a.root.Rename(temp, p)
	}
	if err != nil {
		_ = a.root.Remove(temp)
		http.Error(w, "No se pudo guardar la nota", 500)
		return
	}
	a.saved(w, r, p, content)
}
func (a *App) saved(w http.ResponseWriter, r *http.Request, p string, content []byte) {
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]string{"revision": digest(content), "message": "Guardado"})
		return
	}
	http.Redirect(w, r, "/note?p="+url.QueryEscape(p)+"&message="+url.QueryEscape("Nota guardada"), http.StatusSeeOther)
}
func main() {
	vault := flag.String("vault", "Tecnolac - Administracion", "Carpeta Markdown")
	port := flag.Int("port", 8090, "Puerto local")
	flag.Parse()
	abs, e := filepath.Abs(*vault)
	if e != nil {
		log.Fatal(e)
	}
	root, e := os.OpenRoot(abs)
	if e != nil {
		log.Fatal(e)
	}
	defer root.Close()
	secret := make([]byte, 32)
	if _, e = rand.Read(secret); e != nil {
		log.Fatal(e)
	}
	a := &App{root: root, token: hex.EncodeToString(secret), tmpl: template.Must(template.New("page").Parse(page))}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	log.Printf("Tecnolac: http://%s — Documentos: %s", addr, abs)
	s := &http.Server{Addr: addr, Handler: http.HandlerFunc(a.serve), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second}
	log.Fatal(s.ListenAndServe())
}
