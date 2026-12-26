package rest

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	auditpub "github.com/example/library-loans/services/backend/internal/component/audit/public"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
)

type Server struct {
	cb *command.Bus
	qb *query.Bus
}

func NewServer(cb *command.Bus, qb *query.Bus) *Server {
	return &Server{cb: cb, qb: qb}
}

func (s *Server) Handler(apiToken string) http.Handler {
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	api := http.NewServeMux()

	// Patrons
	api.HandleFunc("POST /api/v1/patrons", s.registerPatron)
	api.HandleFunc("GET /api/v1/patrons", s.listPatrons)
	api.HandleFunc("GET /api/v1/patrons/{id}", s.getPatron)
	api.HandleFunc("PUT /api/v1/patrons/{id}/contact", s.updatePatronContact)
	api.HandleFunc("POST /api/v1/patrons/{id}/suspend", s.suspendPatron)
	api.HandleFunc("POST /api/v1/patrons/{id}/reactivate", s.reactivatePatron)
	api.HandleFunc("DELETE /api/v1/patrons/{id}", s.erasePatron)

	// Catalog
	api.HandleFunc("POST /api/v1/books", s.registerBook)
	api.HandleFunc("POST /api/v1/copies", s.addCopy)
	api.HandleFunc("GET /api/v1/copies", s.listCatalog)
	api.HandleFunc("GET /api/v1/copies/{id}", s.getCopy)
	api.HandleFunc("POST /api/v1/copies/{id}/release", s.releaseCopy)
	api.HandleFunc("POST /api/v1/copies/{id}/retire", s.retireCopy)

	// Loans
	api.HandleFunc("POST /api/v1/loans", s.checkoutCopy)
	api.HandleFunc("GET /api/v1/loans/{id}", s.getLoan)
	api.HandleFunc("POST /api/v1/loans/{id}/return", s.returnCopy)
	api.HandleFunc("GET /api/v1/patrons/{id}/loans", s.listPatronLoans)

	// Fines
	api.HandleFunc("GET /api/v1/patrons/{id}/fines", s.listPatronFines)
	api.HandleFunc("POST /api/v1/fines/{id}/pay", s.payFine)
	api.HandleFunc("POST /api/v1/fines/{id}/waive", s.waiveFine)

	// Audit
	api.HandleFunc("GET /api/v1/audit", s.listAudit)

	root.Handle("/api/", bearerAuth(apiToken, api))
	return root
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func writeCommandError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, patronspub.ErrInvalidInput), errors.Is(err, catalogpub.ErrInvalidInput),
		errors.Is(err, loanspub.ErrInvalidInput), errors.Is(err, finespub.ErrInvalidInput):
		writeJSONError(w, http.StatusBadRequest, "invalid request")
	case errors.Is(err, patronspub.ErrNotFound), errors.Is(err, catalogpub.ErrNotFound),
		errors.Is(err, loanspub.ErrNotFound), errors.Is(err, finespub.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "not found")
	case errors.Is(err, patronspub.ErrErased):
		writeJSONError(w, http.StatusGone, "resource erased")
	case errors.Is(err, patronspub.ErrConflict), errors.Is(err, catalogpub.ErrConflict),
		errors.Is(err, loanspub.ErrConflict), errors.Is(err, finespub.ErrConflict):
		writeJSONError(w, http.StatusConflict, "conflict")
	case command.IsRejected(err):
		writeJSONError(w, http.StatusUnprocessableEntity, "request rejected")
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal error")
	}
}

func (s *Server) registerPatron(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName string `json:"full_name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Address  string `json:"address"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id := uuid.NewString()
	err := s.cb.Dispatch(r.Context(), patronspub.RegisterPatron{
		PatronID: id, FullName: req.FullName, Email: req.Email, Phone: req.Phone, Address: req.Address,
	})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"patron_id": id})
}

func (s *Server) listPatrons(w http.ResponseWriter, r *http.Request) {
	out, err := query.Execute[[]patronspub.PatronView](r.Context(), s.qb, patronspub.ListPatrons{})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	if out == nil {
		out = []patronspub.PatronView{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getPatron(w http.ResponseWriter, r *http.Request) {
	out, err := query.Execute[patronspub.PatronView](r.Context(), s.qb, patronspub.GetPatron{PatronID: r.PathValue("id")})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updatePatronContact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email   string `json:"email"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.cb.Dispatch(r.Context(), patronspub.UpdatePatronContact{
		PatronID: r.PathValue("id"), Email: req.Email, Phone: req.Phone, Address: req.Address,
	}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) suspendPatron(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.cb.Dispatch(r.Context(), patronspub.SuspendPatron{PatronID: r.PathValue("id"), Reason: req.Reason}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "suspended"})
}

func (s *Server) reactivatePatron(w http.ResponseWriter, r *http.Request) {
	if err := s.cb.Dispatch(r.Context(), patronspub.ReactivatePatron{PatronID: r.PathValue("id")}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "active"})
}

func (s *Server) erasePatron(w http.ResponseWriter, r *http.Request) {
	if err := s.cb.Dispatch(r.Context(), patronspub.ErasePatron{PatronID: r.PathValue("id")}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "erased"})
}

func (s *Server) registerBook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ISBN   string `json:"isbn"`
		Title  string `json:"title"`
		Author string `json:"author"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id := uuid.NewString()
	if err := s.cb.Dispatch(r.Context(), catalogpub.RegisterBook{
		BookID: id, ISBN: req.ISBN, Title: req.Title, Author: req.Author,
	}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"book_id": id})
}

func (s *Server) addCopy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BookID  string `json:"book_id"`
		Barcode string `json:"barcode"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id := uuid.NewString()
	if err := s.cb.Dispatch(r.Context(), catalogpub.AddCopy{
		CopyID: id, BookID: req.BookID, Barcode: req.Barcode,
	}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"copy_id": id})
}

func (s *Server) listCatalog(w http.ResponseWriter, r *http.Request) {
	out, err := query.Execute[[]catalogpub.CopyView](r.Context(), s.qb, catalogpub.ListCatalog{})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getCopy(w http.ResponseWriter, r *http.Request) {
	out, err := query.Execute[catalogpub.CopyView](r.Context(), s.qb, catalogpub.GetCopy{CopyID: r.PathValue("id")})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) releaseCopy(w http.ResponseWriter, r *http.Request) {
	if err := s.cb.Dispatch(r.Context(), catalogpub.ReleaseCopyFromQuarantine{CopyID: r.PathValue("id")}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "available"})
}

func (s *Server) retireCopy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.cb.Dispatch(r.Context(), catalogpub.RetireCopy{CopyID: r.PathValue("id"), Reason: req.Reason}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "retired"})
}

func (s *Server) checkoutCopy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PatronID string `json:"patron_id"`
		CopyID   string `json:"copy_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id := uuid.NewString()
	if err := s.cb.Dispatch(r.Context(), loanspub.CheckoutCopy{
		LoanID: id, PatronID: req.PatronID, CopyID: req.CopyID,
	}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"loan_id": id})
}

func (s *Server) getLoan(w http.ResponseWriter, r *http.Request) {
	out, err := query.Execute[loanspub.LoanView](r.Context(), s.qb, loanspub.GetLoan{LoanID: r.PathValue("id")})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) returnCopy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Condition  string     `json:"condition"`
		ReturnedAt *time.Time `json:"returned_at"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.cb.Dispatch(r.Context(), loanspub.ReturnCopy{
		LoanID: r.PathValue("id"), Condition: req.Condition, ReturnedAt: req.ReturnedAt,
	}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "returned"})
}

func (s *Server) listPatronLoans(w http.ResponseWriter, r *http.Request) {
	out, err := query.Execute[[]loanspub.LoanView](r.Context(), s.qb, loanspub.ListPatronLoans{PatronID: r.PathValue("id")})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listPatronFines(w http.ResponseWriter, r *http.Request) {
	out, err := query.Execute[[]finespub.FineView](r.Context(), s.qb, finespub.ListPatronFines{
		PatronID: r.PathValue("id"),
		Status:   r.URL.Query().Get("status"),
	})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) payFine(w http.ResponseWriter, r *http.Request) {
	if err := s.cb.Dispatch(r.Context(), finespub.PayFine{FineID: r.PathValue("id")}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "paid"})
}

func (s *Server) waiveFine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.cb.Dispatch(r.Context(), finespub.WaiveFine{FineID: r.PathValue("id"), Reason: req.Reason}); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "waived"})
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := query.Execute[[]auditpub.AuditRecordView](r.Context(), s.qb, auditpub.ListAuditRecords{
		LoanID:    q.Get("loan_id"),
		PatronID:  q.Get("patron_id"),
		CopyID:    q.Get("copy_id"),
		EventType: q.Get("event_type"),
	})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
