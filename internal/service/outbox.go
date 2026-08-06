package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"vihi-interaction-service/internal/models"
	"vihi-interaction-service/internal/repository"
	natspkg "vihi-interaction-service/pkg/nats"
)

const (
	interactionOutboxBatchSize     = 50
	interactionOutboxLeaseDuration = 30 * time.Second
	// Adaptive polling. 250ms is right when events are flowing, and ruinous
	// when they are not: on a scale-to-zero deployment a 4-per-second query
	// keeps the managed Postgres awake permanently, which is billed by the
	// hour. So back off toward maxPollInterval while the table is empty and
	// snap back to the base interval the moment there is work.
	interactionOutboxPollInterval    = 250 * time.Millisecond
	interactionOutboxMaxPollInterval = 60 * time.Minute
	interactionOutboxMinRetryDelay   = 2 * time.Second
	interactionOutboxMaxRetryDelay   = 5 * time.Minute
	interactionOutboxMaxAttempts     = 25
)

type interactionCloudEventEnvelope struct {
	SpecVersion string          `json:"specversion"`
	Type        string          `json:"type"`
	Source      string          `json:"source"`
	ID          string          `json:"id"`
	Time        time.Time       `json:"time"`
	Data        json.RawMessage `json:"data"`
}

func toJSONMap(value interface{}) (models.JSONMap, error) {
	if value == nil {
		return models.JSONMap{}, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out models.JSONMap
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func newCloudEventEnvelope(eventID, eventType string, payload interface{}) (models.JSONMap, error) {
	dataBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal cloud event payload: %w", err)
	}
	env := interactionCloudEventEnvelope{
		SpecVersion: "1.0",
		Type:        eventType,
		Source:      "/services/interaction-service",
		ID:          eventID,
		Time:        time.Now().UTC(),
		Data:        dataBytes,
	}
	return toJSONMap(env)
}

func (s *InteractionService) enqueueOutboxEventTx(
	ctx context.Context,
	tx *sqlx.Tx,
	eventType string,
	contentID uuid.UUID,
	userID *uuid.UUID,
	aggregateID *uuid.UUID,
	payload interface{},
) (string, error) {
	if tx == nil || s.outboxRepo == nil || s.eventLogRepo == nil || s.natsPublisher == nil {
		return "", nil
	}
	payloadMap, err := toJSONMap(payload)
	if err != nil {
		return "", err
	}
	event := &models.InteractionEventLog{
		ID:          uuid.New(),
		EventType:   eventType,
		ContentID:   contentID,
		UserID:      userID,
		AggregateID: aggregateID,
		Payload:     payloadMap,
	}
	created, err := s.eventLogRepo.CreateTx(ctx, tx, event)
	if err != nil {
		return "", err
	}
	envelope, err := newCloudEventEnvelope(created.ID.String(), eventType, payload)
	if err != nil {
		return "", err
	}
	if _, err := s.outboxRepo.EnqueueTx(ctx, tx, &models.InteractionOutboxEvent{
		InteractionEventID: created.ID,
		Subject:            s.natsPublisher.SubjectEvents(),
		MessageKey:         contentID.String(),
		IdempotencyKey:     created.ID.String(),
		Payload:            envelope,
	}); err != nil {
		return "", err
	}
	nudgeOutboxDispatcher()
	return created.ID.String(), nil
}

// outboxNudge lets the write path tell the dispatcher that work exists, so the
// dispatcher can sleep for a long time without costing latency.
//
// The signal means "go back to fast polling", NOT "poll right now". Rows are
// enqueued inside a transaction and this fires before the commit, so an
// immediate read could miss them. Resetting to the base interval instead means
// the next poll is ~250ms away and the ramp is 250ms -> 1s -> 4s, which picks
// up the committed row without caring exactly when the commit landed.
//
// Buffered depth 1: a pending signal already says everything a second one would.
var outboxNudge = make(chan struct{}, 1)

func nudgeOutboxDispatcher() {
	select {
	case outboxNudge <- struct{}{}:
	default:
	}
}

type InteractionOutboxDispatcher struct {
	repo      *repository.InteractionOutboxRepository
	publisher *natspkg.Publisher
	workerID  string
	stopOnce  sync.Once
	stopCh    chan struct{}
}

func NewInteractionOutboxDispatcher(repo *repository.InteractionOutboxRepository, publisher *natspkg.Publisher) *InteractionOutboxDispatcher {
	return &InteractionOutboxDispatcher{
		repo:      repo,
		publisher: publisher,
		workerID:  fmt.Sprintf("interaction-outbox-%s", uuid.NewString()),
		stopCh:    make(chan struct{}),
	}
}

func (d *InteractionOutboxDispatcher) Start() {
	if d == nil || d.repo == nil || d.publisher == nil {
		return
	}
	go d.loop()
}

func (d *InteractionOutboxDispatcher) Stop() {
	if d == nil {
		return
	}
	d.stopOnce.Do(func() {
		close(d.stopCh)
	})
}

func (d *InteractionOutboxDispatcher) loop() {
	// Start ASLEEP, not at the base interval.
	//
	// The old code polled ~250ms after boot, so every bot that cold-started the
	// container issued a query and woke Postgres before any user had asked for
	// anything. Nothing can be in the outbox that this process has not been
	// told about: rows are written by the in-process write path, which nudges.
	// So the first poll waits for a nudge, and this initial delay is really a
	// safety net that a ~15-minute container never reaches.
	//
	// Rows orphaned by a container that died between commit and dispatch drain
	// on the next write instead of the next boot -- a write is the only thing
	// that can create them, and it resets the loop to the base interval, which
	// then claims the backlog too. See LAZY_DB_PLAN.md.
	delay := interactionOutboxMaxPollInterval
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for {
		select {
		case <-d.stopCh:
			return
		case <-outboxNudge:
			// Something was just written. Drop back to the base interval; the
			// row will be visible by the time the next poll fires.
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			delay = interactionOutboxPollInterval
			timer.Reset(delay)
		case <-timer.C:
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			dispatched, err := d.dispatchOnce(ctx)
			cancel()
			if err != nil {
				slog.Warn("interaction outbox dispatch failed", "error", err)
			}
			if dispatched > 0 {
				delay = interactionOutboxPollInterval
			} else if delay < interactionOutboxMaxPollInterval {
				// x4, not x2: doubling from 250ms needs ~17 min of polling to reach
				// the ceiling, and a Cloud Run instance only lives ~15 min after the
				// last request -- the loop would die still polling and never let the
				// database suspend. x4 is quiet inside 6 min.
				delay *= 4
				if delay > interactionOutboxMaxPollInterval {
					delay = interactionOutboxMaxPollInterval
				}
			}
			timer.Reset(delay)
		}
	}
}

// dispatchOnce returns how many rows it leased so the caller can decide whether
// to keep polling fast or back off.
func (d *InteractionOutboxDispatcher) dispatchOnce(ctx context.Context) (int, error) {
	rows, err := d.repo.LeasePending(ctx, d.workerID, interactionOutboxBatchSize, interactionOutboxLeaseDuration)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	for _, row := range rows {
		if err := d.dispatchRow(ctx, row); err != nil {
			slog.Warn("interaction outbox row dispatch failed", "outbox_id", row.ID, "error", err)
		}
	}
	return len(rows), nil
}

func (d *InteractionOutboxDispatcher) dispatchRow(ctx context.Context, row *models.InteractionOutboxEvent) error {
	if row == nil {
		return nil
	}
	payloadBytes, err := json.Marshal(row.Payload)
	if err != nil {
		_ = d.repo.MarkRetry(ctx, row.ID, time.Now().Add(interactionOutboxMinRetryDelay), err.Error(), row.AttemptCount >= interactionOutboxMaxAttempts)
		return fmt.Errorf("marshal outbox payload: %w", err)
	}
	if err := d.publisher.PublishRaw(ctx, row.Subject, row.MessageKey, row.IdempotencyKey, payloadBytes); err != nil {
		next := nextInteractionRetry(row.AttemptCount)
		_ = d.repo.MarkRetry(ctx, row.ID, next, err.Error(), row.AttemptCount >= interactionOutboxMaxAttempts)
		return err
	}
	return d.repo.MarkDispatched(ctx, row.ID)
}

func nextInteractionRetry(attempt int) time.Time {
	if attempt < 1 {
		attempt = 1
	}
	delay := interactionOutboxMinRetryDelay * time.Duration(1<<(attempt-1))
	if delay > interactionOutboxMaxRetryDelay {
		delay = interactionOutboxMaxRetryDelay
	}
	jitter := time.Duration(rand.Int63n(int64(delay / 4)))
	return time.Now().Add(delay + jitter)
}

func uuidPtr(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func (s *InteractionService) resolveInteractionOwner(ctx context.Context, requesterID, contentID uuid.UUID) (uuid.UUID, error) {
	creatorID, err := s.resolveContentCreatorID(ctx, contentID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.ensureUsersNotBlocked(ctx, requesterID, creatorID); err != nil {
		return uuid.Nil, err
	}
	return creatorID, nil
}

func trimmedStringPtr(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}

type interactionLikePayload struct {
	EventID   string `json:"event_id,omitempty"`
	EventType string `json:"event_type"`
	UserID    string `json:"user_id"`
	ContentID string `json:"content_id"`
	OwnerID   string `json:"owner_id,omitempty"`
	IsLiked   bool   `json:"is_liked"`
	LikeCount int64  `json:"like_count"`
}

type interactionCommentPayload struct {
	EventID          string   `json:"event_id,omitempty"`
	EventType        string   `json:"event_type"`
	UserID           string   `json:"user_id"`
	ContentID        string   `json:"content_id"`
	CommentID        string   `json:"comment_id"`
	ParentID         string   `json:"parent_id,omitempty"`
	ParentUserID     string   `json:"parent_user_id,omitempty"`
	OwnerID          string   `json:"owner_id,omitempty"`
	Content          string   `json:"content,omitempty"`
	CommentCount     int64    `json:"comment_count,omitempty"`
	CountDelta       int64    `json:"count_delta,omitempty"`
	MentionedUserIDs []string `json:"mentioned_user_ids,omitempty"`
}

type interactionSharePayload struct {
	EventID     string `json:"event_id,omitempty"`
	EventType   string `json:"event_type"`
	UserID      string `json:"user_id"`
	ContentID   string `json:"content_id"`
	OwnerID     string `json:"owner_id,omitempty"`
	Platform    string `json:"platform"`
	RecipientID string `json:"recipient_id,omitempty"`
	ShareCount  int64  `json:"share_count"`
}

type interactionBookmarkPayload struct {
	EventID       string `json:"event_id,omitempty"`
	EventType     string `json:"event_type"`
	UserID        string `json:"user_id"`
	ContentID     string `json:"content_id"`
	IsBookmarked  bool   `json:"is_bookmarked"`
	BookmarkCount int64  `json:"bookmark_count"`
}

type interactionViewPayload struct {
	EventID           string  `json:"event_id,omitempty"`
	EventType         string  `json:"event_type"`
	UserID            string  `json:"user_id,omitempty"`
	ContentID         string  `json:"content_id"`
	ViewID            string  `json:"view_id"`
	SessionID         string  `json:"session_id"`
	Source            string  `json:"source,omitempty"`
	ReferrerContentID string  `json:"referrer_content_id,omitempty"`
	WatchTimeMs       int32   `json:"watch_time_ms,omitempty"`
	WatchPercentage   float32 `json:"watch_percentage,omitempty"`
	ReplayCount       int32   `json:"replay_count,omitempty"`
	LoopCount         int32   `json:"loop_count,omitempty"`
	ExitReason        string  `json:"exit_reason,omitempty"`
	IsNewView         bool    `json:"is_new_view,omitempty"`
}

type interactionBehavioralPayload struct {
	EventID            string            `json:"event_id,omitempty"`
	EventType          string            `json:"event_type"`
	UserID             string            `json:"user_id,omitempty"`
	ContentID          string            `json:"content_id"`
	SessionID          string            `json:"session_id"`
	ViewID             string            `json:"view_id,omitempty"`
	BehaviorType       string            `json:"behavior_type"`
	PlaybackPositionMs int32             `json:"playback_position_ms,omitempty"`
	Metadata           map[string]string `json:"metadata,omitempty"`
}
