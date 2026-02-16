package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// VideoEvent represents a behavioral event during video playback
type VideoEvent struct {
	ID              uuid.UUID  `db:"id"`
	VideoID         uuid.UUID  `db:"video_id"`
	UserID          *uuid.UUID `db:"user_id"`
	SessionID       string     `db:"session_id"`
	ViewID          *uuid.UUID `db:"view_id"`
	EventType       string     `db:"event_type"`
	VideoPositionMs *int32     `db:"video_position_ms"`
	ClientTimestamp time.Time  `db:"client_timestamp"`
	ServerTimestamp time.Time  `db:"server_timestamp"`
	Metadata        JSONMap    `db:"metadata"`
}

// JSONMap is a custom type for JSONB columns
type JSONMap map[string]interface{}

// Scan implements the sql.Scanner interface
func (j *JSONMap) Scan(value interface{}) error {
	if value == nil {
		*j = make(JSONMap)
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}
	return json.Unmarshal(bytes, j)
}

// VideoEventType represents different types of video events
type VideoEventType string

const (
	EventTypePlay            VideoEventType = "play"
	EventTypePause           VideoEventType = "pause"
	EventTypeResume          VideoEventType = "resume"
	EventTypeSeek            VideoEventType = "seek"
	EventTypeReplay          VideoEventType = "replay"
	EventTypeSkip            VideoEventType = "skip"
	EventTypeComplete        VideoEventType = "complete"
	EventTypeSoundOn         VideoEventType = "sound_on"
	EventTypeSoundOff        VideoEventType = "sound_off"
	EventTypeFullscreenEnter VideoEventType = "fullscreen_enter"
	EventTypeFullscreenExit  VideoEventType = "fullscreen_exit"
	EventTypeShareIntent     VideoEventType = "share_intent"
	EventTypeCommentOpen     VideoEventType = "comment_open"
	EventTypeProfileTap      VideoEventType = "profile_tap"
	EventTypeHashtagTap      VideoEventType = "hashtag_tap"
	EventTypeSoundTap        VideoEventType = "sound_tap"
	EventTypeLoop            VideoEventType = "loop"
)

// ValidEventTypes contains all valid event types
var ValidEventTypes = map[VideoEventType]bool{
	EventTypePlay:            true,
	EventTypePause:           true,
	EventTypeResume:          true,
	EventTypeSeek:            true,
	EventTypeReplay:          true,
	EventTypeSkip:            true,
	EventTypeComplete:        true,
	EventTypeSoundOn:         true,
	EventTypeSoundOff:        true,
	EventTypeFullscreenEnter: true,
	EventTypeFullscreenExit:  true,
	EventTypeShareIntent:     true,
	EventTypeCommentOpen:     true,
	EventTypeProfileTap:      true,
	EventTypeHashtagTap:      true,
	EventTypeSoundTap:        true,
	EventTypeLoop:            true,
}

// IsValidEventType checks if an event type is valid
func IsValidEventType(eventType string) bool {
	return ValidEventTypes[VideoEventType(eventType)]
}

// IsHighValueEvent returns true if this event type is high-value for recommendations
func IsHighValueEvent(eventType VideoEventType) bool {
	highValueEvents := map[VideoEventType]bool{
		EventTypeReplay:      true,
		EventTypeComplete:    true,
		EventTypeShareIntent: true,
		EventTypeProfileTap:  true,
	}
	return highValueEvents[eventType]
}

// IsNegativeSignal returns true if this event type indicates disinterest
func IsNegativeSignal(eventType VideoEventType) bool {
	negativeEvents := map[VideoEventType]bool{
		EventTypeSkip: true,
	}
	return negativeEvents[eventType]
}
