package v1

type PatientCalled struct {
	EntryID   string `json:"entry_id"`
	PatientID string `json:"patient_id"`
	Room      string `json:"room"`
	CalledAt  string `json:"called_at"`
}

func (PatientCalled) eventName() string { return "PatientCalled" }
