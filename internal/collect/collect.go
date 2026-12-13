// Package collect は、Web サイトの SDK が送るイベントを受け取る。
package collect

import (
	"context"
	"io"
	"log"
	"net/http"
	"time"

	"google.golang.org/protobuf/proto"

	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

// Path は、配信サーバーがイベントを受けるパスである。
// Web サイトのロードバランサーは、Web サイトと同じオリジンのこのパスへのリクエストを配信サーバーに転送する。
const Path = "/madeleine/v1/events"

// maxAge は、補正後の発生日時から受信日時までの時間の上限である。これより古いイベントは記録しない。
// SDK は発生から 10 分を過ぎたイベントを再送しないので、正しい SDK からこれより古いイベントは届かない。1 分は時計の補正の誤差に対する余裕である。
// record は直近 15 分のイベント ID で重複を判定するので、古いイベントを受け付けると重複を見逃しうる。
const maxAge = 11 * time.Minute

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

// Handler は、SDK が Path に POST した CollectRequest を受け取り、Recorder に渡す。
type Handler struct {
	Recorder Recorder
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	receivedAt := time.Now()

	body, err := io.ReadAll(r.Body)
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
		if occurredAt.Before(receivedAt.Add(-maxAge)) {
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
	w.WriteHeader(http.StatusNoContent)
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
