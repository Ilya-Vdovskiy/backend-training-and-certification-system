package learning

import (
	"net/http"
)

func (h *Handler) results(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	page, err := pagination(r)
	if err != nil {
		respond(w, err)
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	if err := h.reconcileEmployee(ctx, p); err != nil {
		respond(w, err)
		return
	}

	var total int
	if err = h.db.QueryRow(ctx, `SELECT count(*) FROM lmsapp.exam_attempts WHERE organization_id=$1 AND user_id=$2 AND status<>'in_progress'`, p.OrganizationID, p.UserID).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT `+attemptColumns+` FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.status<>'in_progress' ORDER BY a.finished_at DESC,a.id DESC LIMIT $3 OFFSET $4`, p.OrganizationID, p.UserID, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []Attempt{}
	for rows.Next() {
		a, e := scanAttempt(rows)
		if e != nil {
			respond(w, e)
			return
		}
		a = publicAttempt(a, false)
		a.Questions = []publicQuestion{}
		a.Answers = []Answer{}
		items = append(items, a)
	}
	if err = rows.Err(); err != nil {
		respond(w, err)
		return
	}
	listJSON(w, items, total, page)
}
