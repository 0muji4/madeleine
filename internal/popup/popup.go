// Package popup は、ポップアップを登録し、その画像を返し、ページビューごとに表示するものを決める。
package popup

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Popup は、担当者が登録したポップアップである。
type Popup struct {
	ID       string `db:"popup_id"`
	Headline string `db:"headline"`
	Body     string `db:"body"`
	// ImageHash は、アップロードした画像の SHA-256 の 16 進数表記である。画像がなければ空である。
	ImageHash string `db:"image_hash"`
	// ImageURL は、メディアの配信先にある画像の https の URL である。ImageHash と同時には持たない。
	ImageURL    string `db:"image_url"`
	ButtonLabel string `db:"button_label"`
	ButtonURL   string `db:"button_url"`
	// Path は、ポップアップを表示するページの URL のパスである。
	Path string `db:"path"`
	// PathMatch は、Path との一致の仕方で、"exact" か "prefix" である。
	PathMatch    string    `db:"path_match"`
	StartsAt     time.Time `db:"starts_at"`
	EndsAt       time.Time `db:"ends_at"`
	RegisteredAt time.Time `db:"registered_at"`
	// BehaviorMatch は、行動の条件の組み合わせ方で、"all"（すべてに一致）か "any"（いずれかに一致）である。
	BehaviorMatch      string              `db:"behavior_match"`
	BehaviorConditions []BehaviorCondition `db:"behavior_conditions"`
}

// BehaviorCondition は、イベントの回数の条件である。
// ページビューの条件は、EventName の代わりに、Path と PathMatch を持つ。
type BehaviorCondition struct {
	EventName string `json:"event_name"`
	Path      string `json:"path"`
	PathMatch string `json:"path_match"`
	Times     int    `json:"times"`
	// Comparison は、回数との比べ方で、"at_least"（以上）か "less_than"（未満）である。
	Comparison string `json:"comparison"`
	// Days は、回数を数える日数である。0 は「このセッション」を表す。
	Days int `json:"days"`
}

// formError は、担当者が入力した値を受け付けない理由である。
type formError struct {
	// field は、受け付けない値の項目である。
	field string
	// message は、担当者に示す文である。
	message string
}

func (e *formError) Error() string {
	return "invalid " + e.field
}

// datetimeLayout は、input 要素の type="datetime-local" が送る日時の形式である。
const datetimeLayout = "2006-01-02T15:04"

// parseForm は、担当者が入力したフォームの値を、location の日時として解釈したポップアップにする。
// 値が正しくなければ、formError を返す。
func parseForm(form url.Values, location *time.Location) (Popup, error) {
	p := Popup{
		Headline:    strings.TrimSpace(form.Get("headline")),
		Body:        strings.TrimSpace(form.Get("body")),
		ImageURL:    strings.TrimSpace(form.Get("image_url")),
		ButtonLabel: strings.TrimSpace(form.Get("button_label")),
		ButtonURL:   strings.TrimSpace(form.Get("button_url")),
		Path:        strings.TrimSpace(form.Get("path")),
		PathMatch:   form.Get("path_match"),
	}
	if p.Headline == "" {
		return Popup{}, &formError{field: "headline", message: "見出しを入力してください。"}
	}
	// HTTPS のページが HTTP の画像を読み込むと、ブラウザは混在コンテンツとして扱う。
	if p.ImageURL != "" && !isHTTPSURL(p.ImageURL) {
		return Popup{}, &formError{field: "image_url", message: "画像の URL には、https で始まる URL を入力してください。"}
	}
	if p.ButtonLabel == "" {
		return Popup{}, &formError{field: "button_label", message: "ボタンの文言を入力してください。"}
	}
	// javascript: のような URL は、ボタンを押したユーザーのブラウザでスクリプトを動かす。
	if !isPath(p.ButtonURL) && !isHTTPSURL(p.ButtonURL) {
		return Popup{}, &formError{field: "button_url", message: "ボタンのリンク先には、/ で始まるパスか、https で始まる URL を入力してください。"}
	}
	if !isPath(p.Path) {
		return Popup{}, &formError{field: "path", message: "表示するページには、/ で始まるパスを入力してください。"}
	}
	if p.PathMatch != "exact" && p.PathMatch != "prefix" {
		return Popup{}, &formError{field: "path_match", message: "パスの一致の仕方を選んでください。"}
	}
	startsAt, err := time.ParseInLocation(datetimeLayout, form.Get("starts_at"), location)
	if err != nil {
		return Popup{}, &formError{field: "starts_at", message: "配信期間の開始日時を入力してください。"}
	}
	endsAt, err := time.ParseInLocation(datetimeLayout, form.Get("ends_at"), location)
	if err != nil {
		return Popup{}, &formError{field: "ends_at", message: "配信期間の終了日時を入力してください。"}
	}
	if !endsAt.After(startsAt) {
		return Popup{}, &formError{field: "ends_at", message: "配信期間の終了日時は、開始日時より後にしてください。"}
	}
	p.StartsAt, p.EndsAt = startsAt, endsAt
	p.BehaviorMatch = form.Get("behavior_match")
	if p.BehaviorMatch != "all" && p.BehaviorMatch != "any" {
		return Popup{}, &formError{field: "behavior_match", message: "行動の条件の組み合わせ方を選んでください。"}
	}
	p.BehaviorConditions = behaviorConditionsInForm(form)
	for _, c := range p.BehaviorConditions {
		if err := checkBehaviorCondition(c); err != nil {
			return Popup{}, err
		}
	}
	return p, nil
}

// behaviorConditionsInForm は、フォームの行動の条件の行のうち、空でない行を返す。値は検査しない。
// ブラウザは、行動の条件の各項目を、行の順に 1 行に 1 つずつ送る。
func behaviorConditionsInForm(form url.Values) []BehaviorCondition {
	var conditions []BehaviorCondition
	for i, eventName := range form["condition_event_name"] {
		c := BehaviorCondition{
			EventName:  strings.TrimSpace(eventName),
			Path:       strings.TrimSpace(form["condition_path"][i]),
			Comparison: form["condition_comparison"][i],
		}
		times := strings.TrimSpace(form["condition_times"][i])
		days := strings.TrimSpace(form["condition_days"][i])
		if c.EventName == "" && c.Path == "" && times == "" && days == "" {
			continue
		}
		// ブラウザは、イベント名の行でも一致の仕方の選択欄の値を送るので、パスのある行でだけ読む。
		if c.Path != "" {
			c.PathMatch = form["condition_path_match"][i]
		}
		// 回数の列は integer なので、32 ビットに収まらない回数は、解釈できない回数と同じく 0 にする。
		if n, err := strconv.ParseInt(times, 10, 32); err == nil {
			c.Times = int(n)
		}
		// 0 は「このセッション」を表すので、日数を入れた行の 0 と解釈できない日数は、範囲の外の -1 にして断る。
		if days != "" {
			c.Days = -1
			if n, err := strconv.Atoi(days); err == nil && n != 0 {
				c.Days = n
			}
		}
		conditions = append(conditions, c)
	}
	return conditions
}

// checkBehaviorCondition は、c が登録できる行動の条件でなければ、formError を返す。
func checkBehaviorCondition(c BehaviorCondition) error {
	if (c.EventName == "") == (c.Path == "") {
		return &formError{field: "behavior_conditions", message: "行動の条件には、イベント名とページビューのパスのどちらか一方を入力してください。"}
	}
	if c.Path != "" && !isPath(c.Path) {
		return &formError{field: "behavior_conditions", message: "行動の条件のページビューのパスには、/ で始まるパスを入力してください。"}
	}
	if c.Path != "" && c.PathMatch != "exact" && c.PathMatch != "prefix" {
		return &formError{field: "behavior_conditions", message: "行動の条件のパスの一致の仕方を選んでください。"}
	}
	if c.Times < 1 {
		return &formError{field: "behavior_conditions", message: "行動の条件の回数には、1 以上の整数を入力してください。"}
	}
	if c.Comparison != "at_least" && c.Comparison != "less_than" {
		return &formError{field: "behavior_conditions", message: "行動の条件の回数を「以上」と「未満」のどちらで比べるかを選んでください。"}
	}
	if c.Days < 0 || c.Days > 30 {
		return &formError{field: "behavior_conditions", message: "行動の条件の日数には、1 から 30 の整数を入力するか、空にしてください。"}
	}
	return nil
}

// isHTTPSURL は、s がホストのある https の URL のときに true を返す。
func isHTTPSURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// isPath は、s が / で始まる、同じオリジンのパスのときに true を返す。
func isPath(s string) bool {
	// ブラウザは \ を / として扱うので、/\ で始まるパスも別のホストを指す。
	if !strings.HasPrefix(s, "/") || strings.Contains(s, `\`) {
		return false
	}
	// url.Parse は、// で始まるパスのホストを Host に入れ、ブラウザが取り除くタブや改行のような制御文字を拒む。
	u, err := url.Parse(s)
	return err == nil && u.Host == ""
}
