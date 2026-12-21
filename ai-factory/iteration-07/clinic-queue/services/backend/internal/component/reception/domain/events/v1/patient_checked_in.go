package v1

type PatientCheckedIn struct {
	EntryID     string `json:"entry_id"`
	PatientID   string `json:"patient_id"`
	Priority    string `json:"priority"`
	VisitReason string `json:"visit_reason"`
	CheckedInAt string `json:"checked_in_at"`
}

func (PatientCheckedIn) eventName() string { return "PatientCheckedIn" }
