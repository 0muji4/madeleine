package popup

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pages は、担当者がポップアップを登録するページである。
type Pages struct {
	pool     *pgxpool.Pool
	location *time.Location
}

// NewPages は、pool のデータベースにポップアップを登録するページを返す。
// 配信期間の日時は、location の日時として扱う。
func NewPages(pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{pool: pool, location: location}
}

var templateFuncs = template.FuncMap{
	// inputDatetime は、t を input 要素の type="datetime-local" の値にする。
	"inputDatetime": func(t time.Time, location *time.Location) string {
		if t.IsZero() {
			return ""
		}
		return t.In(location).Format(datetimeLayout)
	},
	"datetime": func(t time.Time, location *time.Location) string {
		return t.In(location).Format("2006-01-02 15:04")
	},
}

var listTemplate = template.Must(template.New("list").Funcs(templateFuncs).Parse(`<!DOCTYPE html>
<html lang="ja">
<meta charset="utf-8">
<title>ポップアップ</title>
<h1>ポップアップ</h1>
<p><a href="/popups/new">ポップアップを登録する</a></p>
<table>
<tr><th>見出し</th><th>表示するページ</th><th>配信期間</th><th>登録日時</th></tr>
{{range .Popups}}<tr>
<td><a href="/popups/{{.ID}}">{{.Headline}}</a></td>
<td>{{.Path}}（{{if eq .PathMatch "exact"}}完全一致{{else}}前方一致{{end}}）</td>
<td>{{datetime .StartsAt $.Location}} 〜 {{datetime .EndsAt $.Location}}</td>
<td>{{datetime .RegisteredAt $.Location}}</td>
</tr>
{{else}}<tr><td colspan="4">登録したポップアップはない。</td></tr>
{{end}}</table>
`))

var formTemplate = template.Must(template.New("form").Funcs(templateFuncs).Parse(`<!DOCTYPE html>
<html lang="ja">
<meta charset="utf-8">
{{if .Popup.ID}}<title>ポップアップの変更</title>
<h1>ポップアップの変更</h1>
{{else}}<title>ポップアップの登録</title>
<h1>ポップアップの登録</h1>
{{end}}{{with .Message}}<p role="alert">{{.}}</p>
{{end}}<form method="post" action="{{if .Popup.ID}}/popups/{{.Popup.ID}}{{else}}/popups{{end}}">
<p><label>見出し <input name="headline" value="{{.Popup.Headline}}" required></label>
<p><label>本文 <textarea name="body">{{.Popup.Body}}</textarea></label>
<p><label>ボタンの文言 <input name="button_label" value="{{.Popup.ButtonLabel}}" required></label>
<p><label>ボタンのリンク先 <input name="button_url" value="{{.Popup.ButtonURL}}" placeholder="/sale" required></label>
<p><label>表示するページのパス <input name="path" value="{{.Popup.Path}}" placeholder="/items/" required></label>
<label>一致の仕方 <select name="path_match">
<option value="exact"{{if eq .Popup.PathMatch "exact"}} selected{{end}}>完全一致</option>
<option value="prefix"{{if eq .Popup.PathMatch "prefix"}} selected{{end}}>前方一致</option>
</select></label>
<p><label>配信期間の開始日時 <input type="datetime-local" name="starts_at" value="{{inputDatetime .Popup.StartsAt .Location}}" required></label>
<p><label>配信期間の終了日時 <input type="datetime-local" name="ends_at" value="{{inputDatetime .Popup.EndsAt .Location}}" required></label>
<p><button>{{if .Popup.ID}}変更する{{else}}登録する{{end}}</button>
</form>
<p><a href="/popups">一覧に戻る</a></p>
`))

type listData struct {
	Popups   []Popup
	Location *time.Location
}

type formData struct {
	Popup Popup
	// Message は、担当者が入力した値を受け付けなかった理由である。
	Message  string
	Location *time.Location
}

// List は、登録したポップアップの一覧を、登録日時の新しい順に示す。
func (p *Pages) List(w http.ResponseWriter, r *http.Request) {
	popups, err := listPopups(r.Context(), p.pool)
	if err != nil {
		log.Printf("popup: listing popups: %v", err)
		http.Error(w, "listing popups failed", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, listTemplate, listData{Popups: popups, Location: p.location})
}

// NewForm は、ポップアップを登録するフォームを示す。
func (p *Pages) NewForm(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, formTemplate, formData{Popup: Popup{PathMatch: "exact"}, Location: p.location})
}

// Create は、フォームの値のポップアップを登録し、一覧に移る。
func (p *Pages) Create(w http.ResponseWriter, r *http.Request) {
	popup, err := p.readForm(r)
	if err != nil {
		p.renderInvalid(w, r, Popup{}, err)
		return
	}
	if err := insertPopup(r.Context(), p.pool, popup); err != nil {
		log.Printf("popup: registering a popup: %v", err)
		http.Error(w, "registering the popup failed", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/popups", http.StatusSeeOther)
}

// Edit は、パスの id のポップアップを変更するフォームを示す。
func (p *Pages) Edit(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	render(w, http.StatusOK, formTemplate, formData{Popup: popup, Location: p.location})
}

// Update は、パスの id のポップアップをフォームの値に変え、一覧に移る。
func (p *Pages) Update(w http.ResponseWriter, r *http.Request) {
	current, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	popup, err := p.readForm(r)
	if err != nil {
		p.renderInvalid(w, r, current, err)
		return
	}
	popup.ID = current.ID
	err = updatePopup(r.Context(), p.pool, popup)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("popup: changing a popup: %v", err)
		http.Error(w, "changing the popup failed", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/popups", http.StatusSeeOther)
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// popupInPath は、パスの ID のポップアップを返す。
// ポップアップがなければ 404 を、読めなければ 500 をレスポンスに書いて、false を返す。
func (p *Pages) popupInPath(w http.ResponseWriter, r *http.Request) (Popup, bool) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		http.NotFound(w, r)
		return Popup{}, false
	}
	popup, err := getPopup(r.Context(), p.pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return Popup{}, false
	}
	if err != nil {
		log.Printf("popup: getting a popup: %v", err)
		http.Error(w, "getting the popup failed", http.StatusInternalServerError)
		return Popup{}, false
	}
	return popup, true
}

// readForm は、担当者が送ったフォームを読み、ポップアップを返す。値を受け付けなければ、formError を返す。
func (p *Pages) readForm(r *http.Request) (Popup, error) {
	if err := r.ParseForm(); err != nil {
		return Popup{}, &formError{field: "form", message: "フォームを読めませんでした。もう一度送ってください。"}
	}
	return parseForm(r.PostForm, p.location)
}

// renderInvalid は、担当者が入力した値を残したフォームを、受け付けない理由とともに 400 で示す。
func (p *Pages) renderInvalid(w http.ResponseWriter, r *http.Request, current Popup, reason error) {
	message := "入力した値を受け付けられませんでした。"
	if invalid, ok := errors.AsType[*formError](reason); ok {
		message = invalid.message
	}
	form := r.PostForm
	popup := Popup{
		ID:          current.ID,
		Headline:    form.Get("headline"),
		Body:        form.Get("body"),
		ButtonLabel: form.Get("button_label"),
		ButtonURL:   form.Get("button_url"),
		Path:        form.Get("path"),
		PathMatch:   form.Get("path_match"),
	}
	// 解釈できない日時は、入力欄を空にして示す。
	popup.StartsAt, _ = time.ParseInLocation(datetimeLayout, form.Get("starts_at"), p.location)
	popup.EndsAt, _ = time.ParseInLocation(datetimeLayout, form.Get("ends_at"), p.location)
	render(w, http.StatusBadRequest, formTemplate, formData{Popup: popup, Message: message, Location: p.location})
}

func render(w http.ResponseWriter, status int, t *template.Template, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.Execute(w, data); err != nil {
		log.Printf("popup: rendering %s: %v", t.Name(), err)
	}
}
