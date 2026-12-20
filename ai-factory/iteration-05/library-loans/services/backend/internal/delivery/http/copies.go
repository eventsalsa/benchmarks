package http

import (
	"net/http"

	"eventsalsa.dev/cqrs/query"

	cmdsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/commands/v1"
	queriesv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

type catalogCopyRequest struct {
	CopyID      string `json:"copy_id"`
	ISBN        string `json:"isbn"`
	Title       string `json:"title"`
	CatalogedAt string `json:"cataloged_at"`
	CatalogedBy string `json:"cataloged_by"`
}

type checkoutCopyRequest struct {
	LoanID       string `json:"loan_id"`
	CheckedOutAt string `json:"checked_out_at"`
	DueAt        string `json:"due_at"`
	PatronID     string `json:"patron_id"`
}

type returnCopyRequest struct {
	LoanID     string `json:"loan_id"`
	Condition  string `json:"condition"`
	ReturnedAt string `json:"returned_at"`
	ReturnedBy string `json:"returned_by"`
}

type clearDamagedCopyRequest struct {
	ClearedBy string `json:"cleared_by"`
	Notes     string `json:"notes"`
	ClearedAt string `json:"cleared_at"`
}

func (s *Server) catalogCopy(w http.ResponseWriter, r *http.Request) {
	var req catalogCopyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	caller := actorFromContext(r.Context())
	catalogedBy, err := caller.claimActorID(req.CatalogedBy)
	if err != nil {
		writeError(w, err)
		return
	}
	cmd := cmdsv1.CatalogCopy{
		CopyID:      req.CopyID,
		ISBN:        req.ISBN,
		Title:       req.Title,
		CatalogedBy: catalogedBy,
		CatalogedAt: req.CatalogedAt,
	}
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (s *Server) checkoutCopy(w http.ResponseWriter, r *http.Request) {
	var req checkoutCopyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	caller := actorFromContext(r.Context())
	patronID, err := caller.claimActorID(req.PatronID)
	if err != nil {
		writeError(w, err)
		return
	}
	cmd := cmdsv1.CheckoutCopy{
		CopyID:       r.PathValue("copyId"),
		LoanID:       req.LoanID,
		PatronID:     patronID,
		CheckedOutAt: req.CheckedOutAt,
		DueAt:        req.DueAt,
	}
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) returnCopy(w http.ResponseWriter, r *http.Request) {
	var req returnCopyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	caller := actorFromContext(r.Context())
	returnedBy, err := caller.claimActorID(req.ReturnedBy)
	if err != nil {
		writeError(w, err)
		return
	}
	cmd := cmdsv1.ReturnCopy{
		CopyID:     r.PathValue("copyId"),
		LoanID:     req.LoanID,
		ReturnedBy: returnedBy,
		Condition:  req.Condition,
		ReturnedAt: req.ReturnedAt,
	}
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) clearDamagedCopy(w http.ResponseWriter, r *http.Request) {
	var req clearDamagedCopyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	caller := actorFromContext(r.Context())
	clearedBy, err := caller.claimActorID(req.ClearedBy)
	if err != nil {
		writeError(w, err)
		return
	}
	cmd := cmdsv1.ClearDamagedCopy{
		CopyID:    r.PathValue("copyId"),
		ClearedBy: clearedBy,
		Notes:     req.Notes,
		ClearedAt: req.ClearedAt,
	}
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) listCopies(w http.ResponseWriter, r *http.Request) {
	views, err := query.Execute[[]queriesv1.CopyView](r.Context(), s.queries, queriesv1.ListCopies{})
	if err != nil {
		writeError(w, err)
		return
	}
	if views == nil {
		views = make([]queriesv1.CopyView, 0)
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) getCopy(w http.ResponseWriter, r *http.Request) {
	view, err := query.Execute[queriesv1.CopyView](r.Context(), s.queries, queriesv1.GetCopy{CopyID: r.PathValue("copyId")})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
