package v1

type ConsultationOpened struct {
	ConsultationID string `json:"consultation_id"`
	EntryID        string `json:"entry_id"`
	PatientID      string `json:"patient_id"`
	Room           string `json:"room"`
	OpenedAt       string `json:"opened_at"`
}

func (ConsultationOpened) eventName() string { return "ConsultationOpened" }
