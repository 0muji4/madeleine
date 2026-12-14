package popup

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

// Decider は、ページビューごとに、ビジターに表示するポップアップを決める。
type Decider struct {
	pool *pgxpool.Pool
}

// NewDecider は、pool のデータベースを使う Decider を返す。
func NewDecider(pool *pgxpool.Pool) *Decider {
	return &Decider{pool: pool}
}

// Decide は、配信条件に当てはまり、visitorID のビジターにまだ表示していないポップアップのうち、登録日時が最も新しいものを返す。
// なければ nil を返す。
func (d *Decider) Decide(ctx context.Context, visitorID, path string, at time.Time) (*madeleinev1.Popup, error) {
	// 担当者の登録や変更を次のページビューから反映するために、毎回 PostgreSQL から引く。
	p, err := popupToShow(ctx, d.pool, visitorID, path, at)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	imageURL := p.ImageURL
	if p.ImageHash != "" {
		imageURL = "/madeleine/images/" + p.ImageHash
	}
	return &madeleinev1.Popup{
		PopupId:     p.ID,
		Headline:    p.Headline,
		Body:        p.Body,
		ImageUrl:    imageURL,
		ButtonLabel: p.ButtonLabel,
		ButtonUrl:   p.ButtonURL,
	}, nil
}
