package v1

type ClinicalNoteRecorded struct {
	ConsultationID string `json:"consultation_id"`
	PatientID      string `json:"patient_id"`
	NoteID         string `json:"note_id"`
	NoteText       string `json:"note_text"`
	RecordedAt     string `json:"recorded_at"`
}

func (ClinicalNoteRecorded) eventName() string { return "ClinicalNoteRecorded" }
