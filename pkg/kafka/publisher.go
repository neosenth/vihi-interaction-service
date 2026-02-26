package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
)

// PublisherConfig holds Kafka publisher configuration
type PublisherConfig struct {
	Brokers      []string
	TopicEvents  string
	WriteTimeout time.Duration
	RequiredAcks int
}

// Publisher handles Kafka message publishing
type Publisher struct {
	writers map[string]*kafka.Writer
	config  PublisherConfig
}

// NewPublisher creates a new Kafka publisher
func NewPublisher(config PublisherConfig) (*Publisher, error) {
	if len(config.Brokers) == 0 {
		return nil, fmt.Errorf("no Kafka brokers configured")
	}

	writer := &kafka.Writer{
		Addr:         kafka.TCP(config.Brokers...),
		Topic:        config.TopicEvents,
		Balancer:     &kafka.LeastBytes{},
		WriteTimeout: config.WriteTimeout,
		RequiredAcks: kafka.RequiredAcks(config.RequiredAcks),
		Async:        true,
	}

	writers := map[string]*kafka.Writer{
		config.TopicEvents: writer,
	}

	return &Publisher{
		writers: writers,
		config:  config,
	}, nil
}

// Close closes all writers
func (p *Publisher) Close() error {
	var lastErr error
	for _, w := range p.writers {
		if err := w.Close(); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

// Event types
const (
	EventTypeLikeCreated     = "interaction.like.created"
	EventTypeLikeDeleted     = "interaction.like.deleted"
	EventTypeCommentCreated  = "interaction.comment.created"
	EventTypeMentionCreated  = "interaction.mention.created"
	EventTypeReplyCreated    = "interaction.reply.created"
	EventTypeCommentUpdated  = "interaction.comment.updated"
	EventTypeCommentDeleted  = "interaction.comment.deleted"
	EventTypeShareCreated    = "interaction.share.created"
	EventTypeBookmarkCreated = "interaction.bookmark.created"
	EventTypeBookmarkDeleted = "interaction.bookmark.deleted"
	EventTypeViewStarted     = "interaction.view.started"
	EventTypeViewCompleted   = "interaction.view.completed"
	EventTypeBehavioral      = "interaction.behavioral"
)

// BaseEvent contains common event fields
type BaseEvent struct {
	EventID   string    `json:"event_id"`
	EventType string    `json:"event_type"`
	UserID    string    `json:"user_id,omitempty"`
	VideoID   string    `json:"video_id"`
	Timestamp time.Time `json:"timestamp"`
}

// LikeEvent represents a like/unlike event
type LikeEvent struct {
	BaseEvent
	IsLiked      bool   `json:"is_liked"`
	LikeCount    int64  `json:"like_count"`
	DisplayName  string `json:"display_name,omitempty"`
	Username     string `json:"username,omitempty"`
	AvatarURL    string `json:"avatar_url,omitempty"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
}

// CommentEvent represents a comment event
type CommentEvent struct {
	BaseEvent
	CommentID        string   `json:"comment_id"`
	ParentID         string   `json:"parent_id,omitempty"`
	ParentUserID     string   `json:"parent_user_id,omitempty"`
	Content          string   `json:"content,omitempty"` // Only for created events
	CommentCount     int64    `json:"comment_count"`
	CountDelta       int64    `json:"count_delta,omitempty"`
	MentionedUserIDs []string `json:"mentioned_user_ids,omitempty"`
	DisplayName      string   `json:"display_name,omitempty"`
	Username         string   `json:"username,omitempty"`
	AvatarURL        string   `json:"avatar_url,omitempty"`
	ThumbnailURL     string   `json:"thumbnail_url,omitempty"`
}

// ShareEvent represents a share event
type ShareEvent struct {
	BaseEvent
	Platform     string `json:"platform"`
	RecipientID  string `json:"recipient_id,omitempty"`
	ShareCount   int64  `json:"share_count"`
	DisplayName  string `json:"display_name,omitempty"`
	Username     string `json:"username,omitempty"`
	AvatarURL    string `json:"avatar_url,omitempty"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
}

// BookmarkEvent represents a bookmark add/remove event.
type BookmarkEvent struct {
	BaseEvent
	IsBookmarked  bool   `json:"is_bookmarked"`
	BookmarkCount int64  `json:"bookmark_count"`
	DisplayName   string `json:"display_name,omitempty"`
	Username      string `json:"username,omitempty"`
	AvatarURL     string `json:"avatar_url,omitempty"`
	ThumbnailURL  string `json:"thumbnail_url,omitempty"`
}

// ViewEvent represents a view event
type ViewEvent struct {
	BaseEvent
	ViewID          string  `json:"view_id"`
	SessionID       string  `json:"session_id"`
	Source          string  `json:"source,omitempty"`
	ReferrerVideoID string  `json:"referrer_video_id,omitempty"`
	WatchTimeMs     int32   `json:"watch_time_ms"`
	WatchPercentage float32 `json:"watch_percentage"`
	ReplayCount     int32   `json:"replay_count"`
	LoopCount       int32   `json:"loop_count"`
	ExitReason      string  `json:"exit_reason,omitempty"`
	IsNewView       bool    `json:"is_new_view"`
}

// BehavioralEvent represents a behavioral tracking event
type BehavioralEvent struct {
	BaseEvent
	SessionID       string            `json:"session_id"`
	ViewID          string            `json:"view_id,omitempty"`
	BehaviorType    string            `json:"behavior_type"`
	VideoPositionMs int32             `json:"video_position_ms"`
	Metadata        map[string]string `json:"metadata,omitempty"`
}

// PublishLikeEvent publishes a like event
func (p *Publisher) PublishLikeEvent(ctx context.Context, event LikeEvent) error {
	event.EventID = uuid.New().String()
	event.Timestamp = time.Now()
	// Ensure EventType is set if not already
	if event.EventType == "" {
		event.EventType = EventTypeLikeCreated // Defaulting to created, logic might need check based on IsLiked
		if !event.IsLiked {
			event.EventType = EventTypeLikeDeleted
		}
	}
	return p.publish(ctx, p.config.TopicEvents, event.VideoID, event.EventType, event.EventID, event)
}

// PublishCommentEvent publishes a comment event
func (p *Publisher) PublishCommentEvent(ctx context.Context, event CommentEvent) error {
	event.EventID = uuid.New().String()
	event.Timestamp = time.Now()
	if event.EventType == "" {
		event.EventType = EventTypeCommentCreated
	}
	return p.publish(ctx, p.config.TopicEvents, event.VideoID, event.EventType, event.EventID, event)
}

// PublishShareEvent publishes a share event
func (p *Publisher) PublishShareEvent(ctx context.Context, event ShareEvent) error {
	event.EventID = uuid.New().String()
	event.Timestamp = time.Now()
	if event.EventType == "" {
		event.EventType = EventTypeShareCreated
	}
	return p.publish(ctx, p.config.TopicEvents, event.VideoID, event.EventType, event.EventID, event)
}

// PublishBookmarkEvent publishes a bookmark event.
func (p *Publisher) PublishBookmarkEvent(ctx context.Context, event BookmarkEvent) error {
	event.EventID = uuid.New().String()
	event.Timestamp = time.Now()
	if event.EventType == "" {
		event.EventType = EventTypeBookmarkCreated
		if !event.IsBookmarked {
			event.EventType = EventTypeBookmarkDeleted
		}
	}
	return p.publish(ctx, p.config.TopicEvents, event.VideoID, event.EventType, event.EventID, event)
}

// PublishViewEvent publishes a view event
func (p *Publisher) PublishViewEvent(ctx context.Context, event ViewEvent) error {
	event.EventID = uuid.New().String()
	event.Timestamp = time.Now()
	if event.EventType == "" {
		event.EventType = EventTypeViewStarted // Default
		if event.WatchPercentage >= 100 {
			event.EventType = EventTypeViewCompleted
		}
	}
	return p.publish(ctx, p.config.TopicEvents, event.VideoID, event.EventType, event.EventID, event)
}

// PublishBehavioralEvent publishes a behavioral event
func (p *Publisher) PublishBehavioralEvent(ctx context.Context, event BehavioralEvent) error {
	event.EventID = uuid.New().String()
	event.Timestamp = time.Now()
	if event.EventType == "" {
		event.EventType = EventTypeBehavioral
	}
	return p.publish(ctx, p.config.TopicEvents, event.VideoID, event.EventType, event.EventID, event)
}

// PublishBehavioralEvents publishes multiple behavioral events
func (p *Publisher) PublishBehavioralEvents(ctx context.Context, events []BehavioralEvent) error {
	if len(events) == 0 {
		return nil
	}

	messages := make([]kafka.Message, len(events))
	for i, event := range events {
		event.EventID = uuid.New().String()
		event.Timestamp = time.Now()
		if event.EventType == "" {
			event.EventType = EventTypeBehavioral
		}

		dataBytes, err := json.Marshal(event)
		if err != nil {
			continue
		}

		ce := CloudEventEnvelope{
			SpecVersion: "1.0",
			Type:        event.EventType,
			Source:      "/services/interaction-service",
			ID:          event.EventID,
			Time:        event.Timestamp,
			Data:        json.RawMessage(dataBytes),
		}

		ceBytes, err := json.Marshal(ce)
		if err != nil {
			continue
		}

		messages[i] = kafka.Message{
			Key:   []byte(event.VideoID),
			Value: ceBytes,
		}
	}

	writer, ok := p.writers[p.config.TopicEvents]
	if !ok {
		return fmt.Errorf("writer not found for topic: %s", p.config.TopicEvents)
	}

	if err := writer.WriteMessages(ctx, messages...); err != nil {
		slog.Error("Failed to publish batch events",
			"topic", p.config.TopicEvents,
			"count", len(events),
			"error", err)
		return err
	}

	return nil
}

// publish sends a message to the specified topic
func (p *Publisher) publish(ctx context.Context, topic, key, eventType, eventID string, event interface{}) error {
	writer, ok := p.writers[topic]
	if !ok {
		return fmt.Errorf("writer not found for topic: %s", topic)
	}

	dataBytes, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	ce := CloudEventEnvelope{
		SpecVersion: "1.0",
		Type:        eventType,
		Source:      "/services/interaction-service",
		ID:          eventID,
		Time:        time.Now(),
		Data:        json.RawMessage(dataBytes),
	}

	value, err := json.Marshal(ce)
	if err != nil {
		return fmt.Errorf("failed to marshal CloudEvent: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(key),
		Value: value,
	}

	if err := writer.WriteMessages(ctx, msg); err != nil {
		slog.Error("Failed to publish event",
			"topic", topic,
			"key", key,
			"error", err)
		return err
	}

	return nil
}

// CloudEventEnvelope represents the CloudEvents v1.0 structure
type CloudEventEnvelope struct {
	SpecVersion string          `json:"specversion"`
	Type        string          `json:"type"`
	Source      string          `json:"source"`
	ID          string          `json:"id"`
	Time        time.Time       `json:"time"`
	Data        json.RawMessage `json:"data"`
}
