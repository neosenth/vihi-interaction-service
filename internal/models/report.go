package models

import (
	"time"

	"github.com/google/uuid"
)

// Report represents a user report for content violation
type Report struct {
	ID             uuid.UUID  `db:"id"`
	ReporterUserID uuid.UUID  `db:"reporter_user_id"`
	ContentType    string     `db:"content_type"`
	ContentID      uuid.UUID  `db:"content_id"`
	Reason         string     `db:"reason"`
	Details        *string    `db:"details"`
	Status         string     `db:"status"`
	ReviewedBy     *uuid.UUID `db:"reviewed_by"`
	ReviewedAt     *time.Time `db:"reviewed_at"`
	CreatedAt      time.Time  `db:"created_at"`
}

// ContentType represents the type of content being reported
type ContentType string

const (
	ContentTypeVideo   ContentType = "video"
	ContentTypeComment ContentType = "comment"
	ContentTypeUser    ContentType = "user"
)

// ReportReason represents reasons for reporting
type ReportReason string

const (
	ReportReasonSpam           ReportReason = "spam"
	ReportReasonHarassment     ReportReason = "harassment"
	ReportReasonHateSpeech     ReportReason = "hate_speech"
	ReportReasonViolence       ReportReason = "violence"
	ReportReasonNudity         ReportReason = "nudity"
	ReportReasonMisinformation ReportReason = "misinformation"
	ReportReasonCopyright      ReportReason = "copyright"
	ReportReasonSelfHarm       ReportReason = "self_harm"
	ReportReasonOther          ReportReason = "other"
)

// ReportStatus represents the status of a report
type ReportStatus string

const (
	ReportStatusPending   ReportStatus = "pending"
	ReportStatusReviewed  ReportStatus = "reviewed"
	ReportStatusActioned  ReportStatus = "actioned"
	ReportStatusDismissed ReportStatus = "dismissed"
)

// ValidReportReasons contains all valid report reasons
var ValidReportReasons = map[ReportReason]bool{
	ReportReasonSpam:           true,
	ReportReasonHarassment:     true,
	ReportReasonHateSpeech:     true,
	ReportReasonViolence:       true,
	ReportReasonNudity:         true,
	ReportReasonMisinformation: true,
	ReportReasonCopyright:      true,
	ReportReasonSelfHarm:       true,
	ReportReasonOther:          true,
}

// IsValidReportReason checks if a reason is valid
func IsValidReportReason(reason string) bool {
	return ValidReportReasons[ReportReason(reason)]
}
