package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"cepheids-backend/internal/app/ds"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const feedTTL = 24 * time.Hour

type feedCard struct {
	Position int `json:"position"`
	ID       int `json:"id"`
}
type feedBatch struct {
	Cards        []feedCard `json:"cards"`
	PreviousLast int        `json:"previous_last,omitempty"`
}

func cepheidPageParam(ctx *gin.Context, name string, fallback, max int) (int, bool) {
	raw, exists := ctx.GetQuery(name)
	if !exists {
		return fallback, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > max {
		ctx.Status(http.StatusBadRequest)
		return 0, false
	}
	return n, true
}

func (h *Handler) newFeedBatch(exclude []int, previous int) (feedBatch, error) {
	ids, err := h.Repository.RandomPublishedIDs(100, exclude)
	if err != nil {
		return feedBatch{}, err
	}
	if len(ids) < 100 && len(exclude) > 0 {
		ids, err = h.Repository.RandomPublishedIDs(100, nil)
		if err != nil {
			return feedBatch{}, err
		}
	}
	batch := feedBatch{PreviousLast: previous, Cards: make([]feedCard, 0, len(ids))}
	for i, id := range ids {
		batch.Cards = append(batch.Cards, feedCard{Position: i + 1, ID: id})
	}
	return batch, nil
}

func (h *Handler) sessionFeed(ctx *gin.Context, current int) (ds.SpectralClass, error) {
	// Existing integrations without an injected Redis client retain the basic feed.
	if h.FeedRedis == nil {
		if current == 0 {
			return h.Repository.GetFirstClass()
		}
		return h.Repository.GetNextClass(current)
	}
	sid, err := ctx.Cookie("cepheid_feed")
	if _, parseErr := uuid.Parse(sid); err != nil || parseErr != nil {
		sid = uuid.NewString()
		ctx.SetSameSite(http.SameSiteLaxMode)
		ctx.SetCookie("cepheid_feed", sid, int(feedTTL.Seconds()), "/", "", ctx.Request.TLS != nil, true)
	}
	key := "cepheids:feed:" + sid
	var result ds.SpectralClass
	for attempt := 0; attempt < 5; attempt++ {
		err = h.FeedRedis.Watch(ctx.Request.Context(), func(tx *redis.Tx) error {
			var batch feedBatch
			raw, e := tx.Get(ctx.Request.Context(), key).Bytes()
			if e == nil {
				e = json.Unmarshal(raw, &batch)
			}
			if e != nil && !errors.Is(e, redis.Nil) {
				return e
			}
			changed := len(batch.Cards) == 0
			if changed {
				batch, e = h.newFeedBatch(nil, 0)
				if e != nil {
					return e
				}
			}
			index := 0
			if current != 0 && current != batch.PreviousLast {
				for i, card := range batch.Cards {
					if card.ID == current {
						index = i + 1
						break
					}
				}
			}
			for round := 0; round < 2; round++ {
				for ; index < len(batch.Cards); index++ {
					result, e = h.Repository.GetClassByID(batch.Cards[index].ID)
					if e == nil {
						if !changed {
							return tx.Expire(ctx.Request.Context(), key, feedTTL).Err()
						}
						encoded, e := json.Marshal(batch)
						if e != nil {
							return e
						}
						_, e = tx.TxPipelined(ctx.Request.Context(), func(pipe redis.Pipeliner) error {
							return pipe.Set(ctx.Request.Context(), key, encoded, feedTTL).Err()
						})
						return e
					}
					if !errors.Is(e, gorm.ErrRecordNotFound) {
						return e
					}
				}
				exclude := make([]int, 0, len(batch.Cards))
				for _, card := range batch.Cards {
					exclude = append(exclude, card.ID)
				}
				batch, e = h.newFeedBatch(exclude, current)
				if e != nil {
					return e
				}
				changed = true
				index = 0
			}
			return gorm.ErrRecordNotFound
		}, key)
		if !errors.Is(err, redis.TxFailedErr) {
			return result, err
		}
	}
	return result, err
}
