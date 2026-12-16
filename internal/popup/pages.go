package popup

import (
	"encoding/hex"
	"errors"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pages serves the pages on which marketers register popups.
type Pages struct {
	pool     *pgxpool.Pool
	location *time.Location
}

// NewPages returns the pages that register popups in the database of pool.
// The times of delivery periods are treated as times in location.
func NewPages(pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{pool: pool, location: location}
}

var templateFuncs = template.FuncMap{
	// inputDatetime formats t as the value of an input element with type="datetime-local".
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
<tr><th>見出し</th><th>表示するページ</th><th>配信期間</th><th>行動の条件</th><th>登録日時</th></tr>
{{range .Popups}}<tr>
<td><a href="/popups/{{.ID}}">{{.Headline}}</a></td>
<td>{{.Path}}（{{if eq .PathMatch "exact"}}完全一致{{else}}前方一致{{end}}）</td>
<td>{{datetime .StartsAt $.Location}} 〜 {{datetime .EndsAt $.Location}}</td>
<td>{{if .BehaviorConditions}}{{if eq .BehaviorMatch "all"}}すべてに一致{{else}}いずれかに一致{{end}}
<ul>
{{range .BehaviorConditions}}<li>{{with .Days}}過去 {{.}} 日間に {{end}}{{if .EventName}}{{.EventName}} {{else}}パスが {{.Path}} {{if eq .PathMatch "exact"}}の{{else}}で始まる{{end}}ページのページビュー{{end}}が {{.Times}} 回{{if eq .Comparison "at_least"}}以上{{else}}未満{{end}}
{{end}}</ul>{{else}}なし{{end}}</td>
<td>{{datetime .RegisteredAt $.Location}}</td>
</tr>
{{else}}<tr><td colspan="5">登録したポップアップはない。</td></tr>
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
{{end}}<form method="post" action="{{if .Popup.ID}}/popups/{{.Popup.ID}}{{else}}/popups{{end}}" enctype="multipart/form-data">
<p><label>見出し <input name="headline" value="{{.Popup.Headline}}" required></label>
<p><label>本文 <textarea name="body">{{.Popup.Body}}</textarea></label>
<p><label>画像 <input type="file" name="image" accept="image/jpeg,image/png,image/webp,image/gif"></label>
JPEG、PNG、WebP、GIF のどれかで、幅 960 ピクセル以下、200KB 以下の画像
<p><label>または、画像の URL <input type="url" name="image_url" value="{{.Popup.ImageURL}}" placeholder="https://"></label>
{{with .Popup.ImageHash}}<p><img src="/madeleine/images/{{.}}" alt="登録した画像" width="240"><br>
新しい画像を選ぶと置き換える。<label><input type="checkbox" name="remove_image"> 画像を外す</label>
{{end}}<p><label>ボタンの文言 <input name="button_label" value="{{.Popup.ButtonLabel}}" required></label>
<p><label>ボタンのリンク先 <input name="button_url" value="{{.Popup.ButtonURL}}" placeholder="/sale" required></label>
<p><label>表示するページのパス <input name="path" value="{{.Popup.Path}}" placeholder="/items/" required></label>
<label>一致の仕方 <select name="path_match">
<option value="exact"{{if eq .Popup.PathMatch "exact"}} selected{{end}}>完全一致</option>
<option value="prefix"{{if eq .Popup.PathMatch "prefix"}} selected{{end}}>前方一致</option>
</select></label>
<p><label>配信期間の開始日時 <input type="datetime-local" name="starts_at" value="{{inputDatetime .Popup.StartsAt .Location}}" required></label>
<p><label>配信期間の終了日時 <input type="datetime-local" name="ends_at" value="{{inputDatetime .Popup.EndsAt .Location}}" required></label>
<fieldset>
<legend>行動の条件</legend>
<p>イベントの回数の条件。各行には、イベント名か、ページビューのパスのどちらか一方を入力する。日数を空にした行は、このセッションで起きたイベントの回数を数え、日数を入れた行は、過去その日数の間に起きたイベントの回数を数える。空の行は登録しない。
<p><label>組み合わせ方 <select name="behavior_match">
<option value="all"{{if eq .Popup.BehaviorMatch "all"}} selected{{end}}>すべてに一致</option>
<option value="any"{{if eq .Popup.BehaviorMatch "any"}} selected{{end}}>いずれかに一致</option>
</select></label>
<table>
<tr><th>期間</th><th>イベント名</th><th>ページビューのパス</th><th>パスの一致の仕方</th><th>回数</th><th>比べ方</th></tr>
{{range .ConditionRows}}<tr>
<td>過去 <input type="number" name="condition_days" value="{{if gt .Days 0}}{{.Days}}{{end}}" min="1" max="30"> 日間</td>
<td><input name="condition_event_name" value="{{.EventName}}" placeholder="add_to_cart"></td>
<td><input name="condition_path" value="{{.Path}}" placeholder="/items/"></td>
<td><select name="condition_path_match"><option value="exact"{{if eq .PathMatch "exact"}} selected{{end}}>完全一致</option><option value="prefix"{{if eq .PathMatch "prefix"}} selected{{end}}>前方一致</option></select></td>
<td><input type="number" name="condition_times" value="{{with .Times}}{{.}}{{end}}" min="1"> 回</td>
<td><select name="condition_comparison"><option value="at_least"{{if eq .Comparison "at_least"}} selected{{end}}>以上</option><option value="less_than"{{if eq .Comparison "less_than"}} selected{{end}}>未満</option></select></td>
</tr>
{{end}}</table>
</fieldset>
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
	// Message is the reason why the values that the marketer entered were rejected.
	Message  string
	Location *time.Location
}

// conditionRowCount is the number of behavior condition rows in the form.
const conditionRowCount = 5

// ConditionRows returns the behavior condition rows of the form: the popup's conditions followed by empty rows.
func (d formData) ConditionRows() []BehaviorCondition {
	rows := make([]BehaviorCondition, conditionRowCount)
	copy(rows, d.Popup.BehaviorConditions)
	return rows
}

// List shows the registered popups, newest first.
func (p *Pages) List(w http.ResponseWriter, r *http.Request) {
	popups, err := listPopups(r.Context(), p.pool)
	if err != nil {
		log.Printf("popup: listing popups: %v", err)
		http.Error(w, "listing popups failed", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, listTemplate, listData{Popups: popups, Location: p.location})
}

// NewForm shows the form for registering a popup.
func (p *Pages) NewForm(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, formTemplate, formData{Popup: Popup{PathMatch: "exact", BehaviorMatch: "all"}, Location: p.location})
}

// Create registers the popup in the form and moves to the list.
func (p *Pages) Create(w http.ResponseWriter, r *http.Request) {
	popup, img, err := p.readForm(w, r)
	if err != nil {
		p.renderInvalid(w, r, Popup{}, err)
		return
	}
	if _, err := insertPopup(r.Context(), p.pool, popup, img); err != nil {
		log.Printf("popup: registering a popup: %v", err)
		http.Error(w, "registering the popup failed", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/popups", http.StatusSeeOther)
}

// Edit shows the form for changing the popup whose ID is id in the path.
func (p *Pages) Edit(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	render(w, http.StatusOK, formTemplate, formData{Popup: popup, Location: p.location})
}

// Update changes the popup whose ID is id in the path to the values in the form and moves to the list.
func (p *Pages) Update(w http.ResponseWriter, r *http.Request) {
	current, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	popup, img, err := p.readForm(w, r)
	if err != nil {
		p.renderInvalid(w, r, current, err)
		return
	}
	popup.ID = current.ID
	// Browsers cannot put the registered image in a file input, so keep the registered image unless the marketer specifies an image again.
	if img == nil && popup.ImageURL == "" && r.PostFormValue("remove_image") == "" {
		popup.ImageHash = current.ImageHash
	}
	err = updatePopup(r.Context(), p.pool, popup, img)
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

// popupInPath returns the popup whose ID is in the path.
// If there is no such popup it writes 404 to the response, if it cannot read it it writes 500, and it returns false.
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

// maxFormBytes is the maximum size of a form that holds a 200KB image and the text fields.
const maxFormBytes = 1 << 20

// readForm reads the form that the marketer sent and returns the popup and the uploaded image.
// The image is nil if none was uploaded. If a value is rejected, it returns a formError.
func (p *Pages) readForm(w http.ResponseWriter, r *http.Request) (Popup, *uploadedImage, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseMultipartForm(maxFormBytes); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return Popup{}, nil, &formError{field: "image", message: imageTooLargeMessage}
		}
		return Popup{}, nil, &formError{field: "form", message: "フォームを読めませんでした。もう一度送ってください。"}
	}
	popup, err := parseForm(r.PostForm, p.location)
	if err != nil {
		return Popup{}, nil, err
	}
	if r.MultipartForm == nil || len(r.MultipartForm.File["image"]) == 0 {
		return popup, nil, nil
	}
	if popup.ImageURL != "" {
		return Popup{}, nil, &formError{field: "image", message: "画像は、ファイルか URL のどちらか一方で指定してください。"}
	}
	content, err := readFile(r.MultipartForm.File["image"][0])
	if err != nil {
		return Popup{}, nil, &formError{field: "image", message: "画像を読めませんでした。もう一度選んでください。"}
	}
	img, err := checkImage(content)
	if err != nil {
		return Popup{}, nil, err
	}
	popup.ImageHash = hex.EncodeToString(img.hash[:])
	return popup, &img, nil
}

func readFile(header *multipart.FileHeader) ([]byte, error) {
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

// renderInvalid shows with status 400 the form with the values the marketer entered, together with the reason for rejecting them.
// Browsers cannot put a value in a file input, so the form shows the image of current.
func (p *Pages) renderInvalid(w http.ResponseWriter, r *http.Request, current Popup, reason error) {
	message := "入力した値を受け付けられませんでした。"
	if invalid, ok := errors.AsType[*formError](reason); ok {
		message = invalid.message
	}
	form := r.PostForm
	popup := Popup{
		ID:                 current.ID,
		Headline:           form.Get("headline"),
		Body:               form.Get("body"),
		ImageHash:          current.ImageHash,
		ImageURL:           form.Get("image_url"),
		ButtonLabel:        form.Get("button_label"),
		ButtonURL:          form.Get("button_url"),
		Path:               form.Get("path"),
		PathMatch:          form.Get("path_match"),
		BehaviorMatch:      form.Get("behavior_match"),
		BehaviorConditions: behaviorConditionsInForm(form),
	}
	// Show a time that cannot be parsed as an empty input.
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
