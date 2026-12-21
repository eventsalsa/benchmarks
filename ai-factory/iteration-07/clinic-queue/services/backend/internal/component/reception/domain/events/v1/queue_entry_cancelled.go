package v1

type QueueEntryCancelled struct {
	EntryID     string `json:"entry_id"`
	PatientID   string `json:"patient_id"`
	ReasonCode  string `json:"reason_code"`
	CancelledAt string `json:"cancelled_at"`
}

func (QueueEntryCancelled) eventName() string { return "QueueEntryCancelled" }
