// Package collect は、Web サイトの SDK が送るイベントを受け取る。
package collect

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"google.golang.org/protobuf/proto"

	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

// maxBodySize は、受け付けるリクエストボディの大きさの上限である。
// SDK は keepalive の上限により 64KiB 以下のリクエストボディしか送らない。
const maxBodySize = 64 << 10

// maxAge は、SDK が再送をやめる 10 分に、時計の補正の誤差の 1 分を足した値である。
// これより古いイベントは、record が重複を見逃しうるので記録しない。
const maxAge = 11 * time.Minute

// maxAhead は、時計の補正の誤差として見込む 1 分である。補正後の発生日時が受信日時の 1 分後より後のイベントは記録しない。
// 発生日時を未来に偽ったイベントは、発生した順に並べると常に最後に来てしまうからである。
const maxAhead = time.Minute

// Event は、配信サーバーが受け取って発生日時を補正したイベントである。
type Event struct {
	ID        string
	VisitorID string
	Name      string
	// Params の値は、string、int64、float64、bool のどれかである。
	Params     map[string]any
	URL        string
	OccurredAt time.Time
	ReceivedAt time.Time
}

// Recorder は受け取ったイベントを記録する。
type Recorder interface {
	Record(ctx context.Context, events []Event) error
}

// Decider は、ページビューごとに、ビジターに表示するポップアップを決める。
type Decider interface {
	// Decide は、visitorID のビジターが at に path のページを開いたときに表示するポップアップと、
	// ページビューの発生から表示までの待ち時間を返す。表示するポップアップがなければ nil を返す。
	Decide(ctx context.Context, visitorID, path string, at time.Time) (*madeleinev1.Popup, time.Duration, error)
}

// Handler は、SDK が POST した CollectRequest を受け取り、Recorder に渡して、CollectResponse を返す。
type Handler struct {
	Recorder Recorder
	Decider  Decider
	// Origin は、Web サイトのオリジン（例：https://www.example.com）である。
	// ブラウザは同一オリジンの POST にも Origin ヘッダーを付けるので、他のサイトのページが送らせたリクエストは値が一致しない。
	Origin string
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	receivedAt := time.Now()

	if r.Header.Get("Origin") != h.Origin {
		http.Error(w, "the origin is not allowed", http.StatusForbidden)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if errors.As(err, new(*http.MaxBytesError)) {
		http.Error(w, "the request body is too large", http.StatusRequestEntityTooLarge)
		return
	}
	if err != nil {
		http.Error(w, "reading the request body failed", http.StatusBadRequest)
		return
	}
	req := &madeleinev1.CollectRequest{}
	if err := proto.Unmarshal(body, req); err != nil {
		http.Error(w, "the request body is not a CollectRequest", http.StatusBadRequest)
		return
	}
	visitor := setVisitorID(w, r)

	events := make([]Event, 0, len(req.GetEvents()))
	for _, e := range req.GetEvents() {
		occurredAt := correct(e.GetOccurredAtMs(), req.GetSentAtMs(), receivedAt)
		if occurredAt.Before(receivedAt.Add(-maxAge)) || occurredAt.After(receivedAt.Add(maxAhead)) {
			continue
		}
		events = append(events, Event{
			ID:         e.GetEventId(),
			VisitorID:  visitor,
			Name:       e.GetName(),
			Params:     params(e.GetParams()),
			URL:        e.GetUrl(),
			OccurredAt: occurredAt,
			ReceivedAt: receivedAt,
		})
	}

	// 記録に失敗したときは 503 を返し、SDK に再送させる。
	if err := h.Recorder.Record(r.Context(), events); err != nil {
		log.Printf("collect: recording %d events: %v", len(events), err)
		http.Error(w, "recording the events failed", http.StatusServiceUnavailable)
		return
	}
	// 同じリクエストの popup_impression を表示済みとして扱うために、記録した後に決める。
	decisions, err := h.decide(r.Context(), visitor, events, receivedAt)
	if err != nil {
		log.Printf("collect: deciding popups: %v", err)
		http.Error(w, "deciding popups failed", http.StatusServiceUnavailable)
		return
	}
	res, err := proto.Marshal(&madeleinev1.CollectResponse{Decisions: decisions})
	if err != nil {
		log.Printf("collect: marshaling the response: %v", err)
		http.Error(w, "building the response failed", http.StatusInternalServerError)
		return
	}
	// decisions が空で本文が 0 バイトでも、204 ではなく 200 を返し、SDK が成功のレスポンスを 1 通りに扱えるようにする。
	w.Header().Set("Content-Type", "application/protobuf")
	w.WriteHeader(http.StatusOK)
	w.Write(res)
}

func (h *Handler) decide(ctx context.Context, visitorID string, events []Event, at time.Time) ([]*madeleinev1.PopupDecision, error) {
	var decisions []*madeleinev1.PopupDecision
	for _, e := range events {
		if e.Name != "page_view" {
			continue
		}
		u, err := url.Parse(e.URL)
		if err != nil {
			continue
		}
		p, delay, err := h.Decider.Decide(ctx, visitorID, u.Path, at)
		if err != nil {
			return nil, err
		}
		if p != nil {
			decisions = append(decisions, &madeleinev1.PopupDecision{EventId: e.ID, Popup: p, DelayMs: uint32(delay.Milliseconds())})
		}
	}
	return decisions, nil
}

// correct は受信日時と送信日時の差をブラウザの時計のずれとみなして、発生日時を補正する。
// 補正後の発生日時は受信日時から、ブラウザの時計で測った発生から送信までの時間を引いた日時である。
// ネットワークの遅延も時計のずれに含まれるので、補正後の発生日時は遅延の分だけ実際より遅くなる。
func correct(occurredAtMs, sentAtMs int64, receivedAt time.Time) time.Time {
	return receivedAt.Add(-time.Duration(sentAtMs-occurredAtMs) * time.Millisecond)
}

func params(ps map[string]*madeleinev1.Value) map[string]any {
	m := make(map[string]any, len(ps))
	for k, v := range ps {
		switch kind := v.GetKind().(type) {
		case *madeleinev1.Value_StringValue:
			m[k] = kind.StringValue
		case *madeleinev1.Value_IntValue:
			m[k] = kind.IntValue
		case *madeleinev1.Value_DoubleValue:
			m[k] = kind.DoubleValue
		case *madeleinev1.Value_BoolValue:
			m[k] = kind.BoolValue
		}
	}
	return m
}
