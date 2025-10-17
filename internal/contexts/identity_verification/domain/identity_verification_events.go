package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// IdentityVerificationSubmittedEvent 实名认证提交事件
type IdentityVerificationSubmittedEvent struct {
	eventID      string
	aggregateID  string
	userID       string
	submittedAt  time.Time
	occurredOn   time.Time
	eventVersion int
}

// NewIdentityVerificationSubmittedEvent 创建实名认证提交事件
func NewIdentityVerificationSubmittedEvent(aggregateID, userID string, submittedAt time.Time) *IdentityVerificationSubmittedEvent {
	return &IdentityVerificationSubmittedEvent{
		eventID:      uuid.New().String(),
		aggregateID:  aggregateID,
		userID:       userID,
		submittedAt:  submittedAt,
		occurredOn:   time.Now(),
		eventVersion: 1,
	}
}

func (e *IdentityVerificationSubmittedEvent) EventID() string { return e.eventID }
func (e *IdentityVerificationSubmittedEvent) EventType() string {
	return "IdentityVerificationSubmitted"
}
func (e *IdentityVerificationSubmittedEvent) AggregateID() string   { return e.aggregateID }
func (e *IdentityVerificationSubmittedEvent) AggregateType() string { return "IdentityVerification" }
func (e *IdentityVerificationSubmittedEvent) OccurredOn() time.Time { return e.occurredOn }
func (e *IdentityVerificationSubmittedEvent) EventVersion() int     { return e.eventVersion }

func (e *IdentityVerificationSubmittedEvent) EventData() map[string]any {
	return map[string]any{
		"user_id":      e.userID,
		"submitted_at": e.submittedAt,
	}
}

func (e *IdentityVerificationSubmittedEvent) Serialize() ([]byte, error) {
	return json.Marshal(e.EventData())
}

// IdentityVerificationVerifiedEvent 实名认证通过事件
type IdentityVerificationVerifiedEvent struct {
	eventID      string
	aggregateID  string
	userID       string
	verifierID   string
	verifiedAt   time.Time
	occurredOn   time.Time
	eventVersion int
}

// NewIdentityVerificationVerifiedEvent 创建实名认证通过事件
func NewIdentityVerificationVerifiedEvent(aggregateID, userID, verifierID string, verifiedAt time.Time) *IdentityVerificationVerifiedEvent {
	return &IdentityVerificationVerifiedEvent{
		eventID:      uuid.New().String(),
		aggregateID:  aggregateID,
		userID:       userID,
		verifierID:   verifierID,
		verifiedAt:   verifiedAt,
		occurredOn:   time.Now(),
		eventVersion: 1,
	}
}

func (e *IdentityVerificationVerifiedEvent) EventID() string       { return e.eventID }
func (e *IdentityVerificationVerifiedEvent) EventType() string     { return "IdentityVerificationVerified" }
func (e *IdentityVerificationVerifiedEvent) AggregateID() string   { return e.aggregateID }
func (e *IdentityVerificationVerifiedEvent) AggregateType() string { return "IdentityVerification" }
func (e *IdentityVerificationVerifiedEvent) OccurredOn() time.Time { return e.occurredOn }
func (e *IdentityVerificationVerifiedEvent) EventVersion() int     { return e.eventVersion }

func (e *IdentityVerificationVerifiedEvent) EventData() map[string]any {
	return map[string]any{
		"user_id":     e.userID,
		"verifier_id": e.verifierID,
		"verified_at": e.verifiedAt,
	}
}

func (e *IdentityVerificationVerifiedEvent) Serialize() ([]byte, error) {
	return json.Marshal(e.EventData())
}

// IdentityVerificationRejectedEvent 实名认证拒绝事件
type IdentityVerificationRejectedEvent struct {
	eventID         string
	aggregateID     string
	userID          string
	verifierID      string
	rejectionReason string
	rejectedAt      time.Time
	occurredOn      time.Time
	eventVersion    int
}

// NewIdentityVerificationRejectedEvent 创建实名认证拒绝事件
func NewIdentityVerificationRejectedEvent(aggregateID, userID, verifierID, rejectionReason string, rejectedAt time.Time) *IdentityVerificationRejectedEvent {
	return &IdentityVerificationRejectedEvent{
		eventID:         uuid.New().String(),
		aggregateID:     aggregateID,
		userID:          userID,
		verifierID:      verifierID,
		rejectionReason: rejectionReason,
		rejectedAt:      rejectedAt,
		occurredOn:      time.Now(),
		eventVersion:    1,
	}
}

func (e *IdentityVerificationRejectedEvent) EventID() string       { return e.eventID }
func (e *IdentityVerificationRejectedEvent) EventType() string     { return "IdentityVerificationRejected" }
func (e *IdentityVerificationRejectedEvent) AggregateID() string   { return e.aggregateID }
func (e *IdentityVerificationRejectedEvent) AggregateType() string { return "IdentityVerification" }
func (e *IdentityVerificationRejectedEvent) OccurredOn() time.Time { return e.occurredOn }
func (e *IdentityVerificationRejectedEvent) EventVersion() int     { return e.eventVersion }

func (e *IdentityVerificationRejectedEvent) EventData() map[string]any {
	return map[string]any{
		"user_id":          e.userID,
		"verifier_id":      e.verifierID,
		"rejection_reason": e.rejectionReason,
		"rejected_at":      e.rejectedAt,
	}
}

func (e *IdentityVerificationRejectedEvent) Serialize() ([]byte, error) {
	return json.Marshal(e.EventData())
}

// IdentityVerificationExpiredEvent 实名认证过期事件
type IdentityVerificationExpiredEvent struct {
	eventID      string
	aggregateID  string
	userID       string
	expiredAt    time.Time
	occurredOn   time.Time
	eventVersion int
}

// NewIdentityVerificationExpiredEvent 创建实名认证过期事件
func NewIdentityVerificationExpiredEvent(aggregateID, userID string, expiredAt time.Time) *IdentityVerificationExpiredEvent {
	return &IdentityVerificationExpiredEvent{
		eventID:      uuid.New().String(),
		aggregateID:  aggregateID,
		userID:       userID,
		expiredAt:    expiredAt,
		occurredOn:   time.Now(),
		eventVersion: 1,
	}
}

func (e *IdentityVerificationExpiredEvent) EventID() string       { return e.eventID }
func (e *IdentityVerificationExpiredEvent) EventType() string     { return "IdentityVerificationExpired" }
func (e *IdentityVerificationExpiredEvent) AggregateID() string   { return e.aggregateID }
func (e *IdentityVerificationExpiredEvent) AggregateType() string { return "IdentityVerification" }
func (e *IdentityVerificationExpiredEvent) OccurredOn() time.Time { return e.occurredOn }
func (e *IdentityVerificationExpiredEvent) EventVersion() int     { return e.eventVersion }

func (e *IdentityVerificationExpiredEvent) EventData() map[string]any {
	return map[string]any{
		"user_id":    e.userID,
		"expired_at": e.expiredAt,
	}
}

func (e *IdentityVerificationExpiredEvent) Serialize() ([]byte, error) {
	return json.Marshal(e.EventData())
}

// IdentityVerificationResubmittedEvent 实名认证重新提交事件
type IdentityVerificationResubmittedEvent struct {
	eventID       string
	aggregateID   string
	userID        string
	resubmittedAt time.Time
	occurredOn    time.Time
	eventVersion  int
}

// NewIdentityVerificationResubmittedEvent 创建实名认证重新提交事件
func NewIdentityVerificationResubmittedEvent(aggregateID, userID string, resubmittedAt time.Time) *IdentityVerificationResubmittedEvent {
	return &IdentityVerificationResubmittedEvent{
		eventID:       uuid.New().String(),
		aggregateID:   aggregateID,
		userID:        userID,
		resubmittedAt: resubmittedAt,
		occurredOn:    time.Now(),
		eventVersion:  1,
	}
}

func (e *IdentityVerificationResubmittedEvent) EventID() string { return e.eventID }
func (e *IdentityVerificationResubmittedEvent) EventType() string {
	return "IdentityVerificationResubmitted"
}
func (e *IdentityVerificationResubmittedEvent) AggregateID() string   { return e.aggregateID }
func (e *IdentityVerificationResubmittedEvent) AggregateType() string { return "IdentityVerification" }
func (e *IdentityVerificationResubmittedEvent) OccurredOn() time.Time { return e.occurredOn }
func (e *IdentityVerificationResubmittedEvent) EventVersion() int     { return e.eventVersion }

func (e *IdentityVerificationResubmittedEvent) EventData() map[string]any {
	return map[string]any{
		"user_id":        e.userID,
		"resubmitted_at": e.resubmittedAt,
	}
}

func (e *IdentityVerificationResubmittedEvent) Serialize() ([]byte, error) {
	return json.Marshal(e.EventData())
}

// Getter methods for IdentityVerificationSubmittedEvent
func (e *IdentityVerificationSubmittedEvent) UserID() string         { return e.userID }
func (e *IdentityVerificationSubmittedEvent) SubmittedAt() time.Time { return e.submittedAt }

// Getter methods for IdentityVerificationVerifiedEvent
func (e *IdentityVerificationVerifiedEvent) UserID() string        { return e.userID }
func (e *IdentityVerificationVerifiedEvent) VerifierID() string    { return e.verifierID }
func (e *IdentityVerificationVerifiedEvent) VerifiedAt() time.Time { return e.verifiedAt }

// Getter methods for IdentityVerificationRejectedEvent
func (e *IdentityVerificationRejectedEvent) UserID() string        { return e.userID }
func (e *IdentityVerificationRejectedEvent) VerifierID() string    { return e.verifierID }
func (e *IdentityVerificationRejectedEvent) Reason() string        { return e.rejectionReason }
func (e *IdentityVerificationRejectedEvent) RejectedAt() time.Time { return e.rejectedAt }

// Getter methods for IdentityVerificationExpiredEvent
func (e *IdentityVerificationExpiredEvent) UserID() string       { return e.userID }
func (e *IdentityVerificationExpiredEvent) ExpiredAt() time.Time { return e.expiredAt }

// Getter methods for IdentityVerificationResubmittedEvent
func (e *IdentityVerificationResubmittedEvent) UserID() string           { return e.userID }
func (e *IdentityVerificationResubmittedEvent) ResubmittedAt() time.Time { return e.resubmittedAt }
