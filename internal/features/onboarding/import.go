package onboarding

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/user"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const csvHeader = "last_name,first_name,email,login,subdivision_id,role,status,position"

type rowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}
type importReport struct {
	Valid        bool        `json:"valid"`
	DryRun       bool        `json:"dry_run"`
	Count        int         `json:"count"`
	Imported     int         `json:"imported"`
	Errors       []rowError  `json:"errors"`
	Confirmation string      `json:"confirmation,omitempty"`
	UserIDs      []uuid.UUID `json:"user_ids,omitempty"`
}

func parseCSV(raw string, p coreauth.Principal) ([]user.BulkRecord, []rowError) {
	records := []user.BulkRecord{}
	errs := []rowError{}
	if len(raw) > 512*1024 {
		return records, []rowError{{0, "Файл должен быть меньше 512 КБ."}}
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, "\ufeff")))
	reader.FieldsPerRecord = 8
	header, err := reader.Read()
	if err != nil || strings.Join(header, ",") != csvHeader {
		return records, []rowError{{1, "Заголовок не совпадает с шаблоном CSV."}}
	}
	emails, logins := map[string]bool{}, map[string]bool{}
	for row := 2; ; row++ {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if row > 501 {
			errs = append(errs, rowError{row, "Не более 500 сотрудников в одном файле."})
			break
		}
		if err != nil {
			errs = append(errs, rowError{row, "Неверный формат строки CSV."})
			if len(errs) > 50 {
				break
			}
			continue
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		id, _ := uuid.Parse(fields[4])
		v := user.BulkRecord{LastName: fields[0], FirstName: fields[1], Email: strings.ToLower(fields[2]), Login: strings.ToLower(fields[3]), SubdivisionID: id, Role: fields[5], Status: fields[6], Position: fields[7]}
		if !v.Valid(p) {
			errs = append(errs, rowError{row, "Проверьте имя, фамилию, email, логин, должность, роль, статус и доступ к подразделению."})
		}
		if emails[v.Email] || logins[v.Login] {
			errs = append(errs, rowError{row, "Email или логин повторяются в файле."})
		}
		emails[v.Email] = true
		logins[v.Login] = true
		records = append(records, v)
	}
	if len(records) == 0 && len(errs) == 0 {
		errs = append(errs, rowError{2, "Добавьте хотя бы одного сотрудника."})
	}
	return records, errs
}
func importConfirmation(raw string, p coreauth.Principal) string {
	sum := sha256.Sum256([]byte(p.OrganizationID.String() + "\n" + p.UserID.String() + "\n" + raw))
	return hex.EncodeToString(sum[:])
}
func (h *Handler) Template(w http.ResponseWriter, r *http.Request) {
	if _, ok := manager(r); !ok {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="people-template.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, csvHeader+"\n")
}
func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	p, ok := manager(r)
	if !ok {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	var body struct {
		CSV          string `json:"csv"`
		DryRun       bool   `json:"dry_run"`
		Confirmation string `json:"confirmation"`
	}
	if adminapi.Decode(r, &body) != nil {
		adminapi.Error(w, 400, "invalid request")
		return
	}
	records, errs := parseCSV(body.CSV, p)
	report := importReport{DryRun: body.DryRun, Count: len(records), Errors: errs}
	if len(errs) > 0 {
		adminapi.JSON(w, 200, report)
		return
	}
	if !body.DryRun && body.Confirmation != importConfirmation(body.CSV, p) {
		adminapi.Error(w, 409, "validate this CSV before confirming import")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	defer tx.Rollback(ctx)
	var org uuid.UUID
	if tx.QueryRow(ctx, `SELECT id FROM lmsapp.organizations WHERE id=$1 AND is_active AND archived_at IS NULL FOR UPDATE`, p.OrganizationID).Scan(&org) != nil {
		adminapi.Error(w, 409, "organization unavailable")
		return
	}
	var capacity, occupied int
	if err = tx.QueryRow(ctx, `SELECT max_users,(SELECT count(*) FROM lmsapp.users WHERE organization_id=$1 AND role<>'super_admin' AND archived_at IS NULL AND status<>'archived') FROM lmsapp.organization_limits WHERE organization_id=$1`, p.OrganizationID).Scan(&capacity, &occupied); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	for i := range records {
		if occupied+i >= capacity {
			report.Errors = append(report.Errors, rowError{i + 2, "Превышен лимит сотрудников организации."})
		}
	}
	for i, v := range records {
		if resourcescope.Validate(ctx, tx, p, []uuid.UUID{v.SubdivisionID}) != nil {
			report.Errors = append(report.Errors, rowError{i + 2, "Подразделение не существует или недоступно."})
			continue
		}
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.users WHERE lower(email)=lower($1)) OR EXISTS(SELECT 1 FROM lmsapp.auth_details WHERE lower(login)=lower($2))`, v.Email, v.Login).Scan(&exists); err != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
		if exists {
			report.Errors = append(report.Errors, rowError{i + 2, "Email или логин уже используются."})
		}
	}
	if len(report.Errors) > 0 {
		adminapi.JSON(w, 200, report)
		return
	}
	report.Valid = true
	if body.DryRun {
		report.Confirmation = importConfirmation(body.CSV, p)
		adminapi.JSON(w, 200, report)
		return
	}
	token, _, err := secret()
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(token), 12)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	for i, v := range records {
		id, e := user.InsertBulk(ctx, tx, p, v, string(hash))
		if e != nil {
			if status := dbStatus(e); status == 409 {
				adminapi.JSON(w, 409, importReport{Count: len(records), Errors: []rowError{{i + 2, "Превышен лимит сотрудников или email/логин уже используется. Ни одна строка не импортирована."}}})
				return
			}
			adminapi.Error(w, dbStatus(e), fmt.Sprintf("could not import row %d", i+2))
			return
		}
		report.UserIDs = append(report.UserIDs, id)
	}
	if err = tx.Commit(ctx); err != nil {
		adminapi.Error(w, dbStatus(err), "could not import users")
		return
	}
	report.Imported = len(records)
	adminapi.JSON(w, 201, report)
}
