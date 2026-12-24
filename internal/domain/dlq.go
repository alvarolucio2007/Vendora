package domain

import (
	"encoding/json"
	"time"
)

type DLQMessage struct {
	OriginalSubject string
	Consumer        string
	Reason          string
	DeliveryCount   uint64
	FailedAt        time.Time
	Payload         json.RawMessage
	Headers         map[string]string
}
