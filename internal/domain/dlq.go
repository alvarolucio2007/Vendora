package domain

import (
	"encoding/json"
	"time"
)

// DLQMessage captures an unrecoverable event envelope for dead letter queue
// (DLQ) publishing, auditing, and replay.
type DLQMessage struct {
	OriginalSubject string
	Consumer        string
	Reason          string
	DeliveryCount   uint64
	FailedAt        time.Time
	Payload         json.RawMessage
	Headers         map[string]string
}
