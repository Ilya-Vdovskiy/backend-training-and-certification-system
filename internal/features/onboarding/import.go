package onboarding

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/user"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type rowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type importInvitation struct {
	FirstName  string    `json:"first_name"`
	LastName   string    `json:"last_name"`
	Login      string    `json:"login"`
	AcceptPath string    `json:"accept_path"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type importReport struct {
	Valid        bool               `json:"valid"`
	DryRun       bool               `json:"dry_run"`
	Count        int                `json:"count"`
	Imported     int                `json:"imported"`
	Errors       []rowError         `json:"errors"`
	Confirmation string             `json:"confirmation,omitempty"`
	UserIDs      []uuid.UUID        `json:"user_ids,omitempty"`
	Invitations  []importInvitation `json:"invitations,omitempty"`
}

func importConfirmation(raw string, p coreauth.Principal, nonce string) string {
	sum := sha256.Sum256([]byte(nonce + "\n" + p.OrganizationID.String() + "\n" + p.UserID.String() + "\n" + raw))
	return nonce + "." + hex.EncodeToString(sum[:])
}

func validConfirmation(raw string, p coreauth.Principal, confirmation string) bool {
	nonce, _, found := strings.Cut(confirmation, ".")
	_, valid := hashToken(nonce)
	return found && valid && confirmation == importConfirmation(raw, p, nonce)
}

// The random preview confirmation lets a retry reconstruct the same invitation
// links. The database only stores each token's hash, as for earlier invitations.
func importTokens(confirmation string, count int) (tokens []string, hashes [][]byte) {
	tokens = make([]string, count)
	hashes = make([][]byte, count)
	for i := range tokens {
		mac := hmac.New(sha256.New, []byte(confirmation))
		_, _ = io.WriteString(mac, "employee-import-invitation:"+strconv.Itoa(i))
		tokens[i] = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
		hashes[i], _ = hashToken(tokens[i])
	}
	return tokens, hashes
}

func (h *Handler) Template(w http.ResponseWriter, r *http.Request) {
	if _, ok := manager(r); !ok {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="people-template.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, "\ufeff")
	writer := csv.NewWriter(w)
	writer.Comma = ';'
	writer.UseCRLF = true
	_ = writer.Write(csvHeader)
	writer.Flush()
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
	rows, rowErrors := parseCSV(body.CSV)
	report := importReport{DryRun: body.DryRun, Count: len(rows), Errors: rowErrors}
	if len(rowErrors) > 0 {
		adminapi.JSON(w, 200, report)
		return
	}
	if !body.DryRun && !validConfirmation(body.CSV, p, body.Confirmation) {
		adminapi.Error(w, 409, "Сначала проверьте этот файл перед импортом.")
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
	if err = lockOrganization(ctx, tx, p); err != nil {
		if errors.Is(err, pool.ErrNoRows) {
			adminapi.Error(w, 409, "organization unavailable")
		} else {
			adminapi.Error(w, 503, "service unavailable")
		}
		return
	}
	var activeManager bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.users
		WHERE id=$1 AND organization_id=$2 AND role::text=$3 AND status='active' AND archived_at IS NULL)`, p.UserID, p.OrganizationID, p.Role).Scan(&activeManager); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	if !activeManager {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	var tokens []string
	var hashes [][]byte
	if !body.DryRun {
		tokens, hashes = importTokens(body.Confirmation, len(rows))
		if replayImport(ctx, tx, w, p, tokens, hashes, &report) {
			return
		}
	}
	if err = checkImport(ctx, tx, p, rows, &report); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	if len(report.Errors) > 0 {
		adminapi.JSON(w, 200, report)
		return
	}
	if body.DryRun {
		nonce, _, err := secret()
		if err != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
		report.Valid = true
		report.Confirmation = importConfirmation(body.CSV, p, nonce)
		adminapi.JSON(w, 200, report)
		return
	}
	commitImport(ctx, tx, w, p, rows, tokens, hashes, &report)
}

func replayImport(ctx context.Context, tx pool.Tx, w http.ResponseWriter, p coreauth.Principal, tokens []string, hashes [][]byte, report *importReport) bool {
	records, err := tx.Query(ctx, `SELECT input.ordinality,u.id,u.first_name,u.last_name,a.login,i.expires_at,
		(p.role='owner' OR EXISTS(SELECT 1 FROM lmsapp.admin_subdivisions s
		 WHERE s.organization_id=i.organization_id AND s.user_id=p.id AND s.subdivision_id=u.subdivision_id))
		FROM unnest($3::bytea[]) WITH ORDINALITY AS input(hash,ordinality)
		JOIN lmsapp.user_invitations i ON i.token_hash=input.hash
		JOIN lmsapp.users u ON u.id=i.user_id AND u.organization_id=i.organization_id
		JOIN lmsapp.auth_details a ON a.user_id=u.id
		JOIN lmsapp.users p ON p.id=i.created_by
		WHERE i.organization_id=$1 AND i.created_by=$2 ORDER BY input.ordinality`, p.OrganizationID, p.UserID, hashes)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return true
	}
	defer records.Close()
	canRead := true
	for records.Next() {
		var ordinal int
		var id uuid.UUID
		var item importInvitation
		var permitted bool
		if err := records.Scan(&ordinal, &id, &item.FirstName, &item.LastName, &item.Login, &item.ExpiresAt, &permitted); err != nil || ordinal < 1 || ordinal > len(tokens) {
			adminapi.Error(w, 503, "service unavailable")
			return true
		}
		canRead = canRead && permitted
		item.AcceptPath = "/invite#token=" + tokens[ordinal-1]
		report.Invitations = append(report.Invitations, item)
		report.UserIDs = append(report.UserIDs, id)
	}
	if err := records.Err(); err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return true
	}
	if len(report.UserIDs) == 0 {
		return false
	}
	if len(report.UserIDs) != report.Count || !canRead {
		adminapi.Error(w, 409, "Файл уже импортирован. Часть записей или ссылок больше недоступна.")
		return true
	}
	report.Valid = true
	report.Imported = report.Count
	adminapi.JSON(w, 201, report)
	return true
}

func checkImport(ctx context.Context, tx pool.Tx, p coreauth.Principal, rows []importRow, report *importReport) error {
	var capacity, occupied int
	if err := tx.QueryRow(ctx, `SELECT max_users,(SELECT count(*) FROM lmsapp.users WHERE organization_id=$1 AND role<>'super_admin' AND archived_at IS NULL AND status<>'archived') FROM lmsapp.organization_limits WHERE organization_id=$1`, p.OrganizationID).Scan(&capacity, &occupied); err != nil {
		return err
	}
	departments := map[string][]uuid.UUID{}
	d, err := tx.Query(ctx, `SELECT d.id,d.name FROM lmsapp.subdivisions d
		WHERE d.organization_id=$1 AND d.is_active AND d.archived_at IS NULL AND ($2='owner' OR EXISTS(
		 SELECT 1 FROM lmsapp.admin_subdivisions s WHERE s.organization_id=d.organization_id AND s.user_id=$3 AND s.subdivision_id=d.id))`, p.OrganizationID, p.Role, p.UserID)
	if err != nil {
		return err
	}
	defer d.Close()
	for d.Next() {
		var id uuid.UUID
		var name string
		if err = d.Scan(&id, &name); err != nil {
			return err
		}
		name = strings.ToLower(strings.TrimSpace(name))
		departments[name] = append(departments[name], id)
	}
	if err = d.Err(); err != nil {
		return err
	}
	d.Close()
	for i := range rows {
		r := &rows[i]
		if occupied+i >= capacity {
			report.Errors = append(report.Errors, rowError{r.Line, "Превышен лимит сотрудников организации."})
		}
		ids := departments[strings.ToLower(r.Subdivision)]
		if len(ids) != 1 {
			report.Errors = append(report.Errors, rowError{r.Line, "Укажите одно точное название доступного подразделения."})
			continue
		}
		r.User.SubdivisionID = ids[0]
		if !r.User.Valid(p) {
			report.Errors = append(report.Errors, rowError{r.Line, "Проверьте длину имени, фамилии и должности, формат почты, телефона и контактов."})
			continue
		}
		if r.User.Email != "" {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.users WHERE lower(email)=lower($1))`, r.User.Email).Scan(&exists); err != nil {
				return err
			}
			if exists {
				report.Errors = append(report.Errors, rowError{r.Line, "Почта уже используется."})
			}
		}
	}
	return nil
}

func commitImport(ctx context.Context, tx pool.Tx, w http.ResponseWriter, p coreauth.Principal, rows []importRow, tokens []string, hashes [][]byte, report *importReport) {
	initialSecret, _, err := secret()
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(initialSecret), 12)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	// The initial password is never output. Only invitation acceptance sets a usable password.
	expires := time.Now().Add(72 * time.Hour).Truncate(time.Microsecond)
	nextSuffix := map[string]int{}
	for i, row := range rows {
		v := row.User
		id, login, suffix, err := user.InsertBulk(ctx, tx, p, v, string(passwordHash), max(1, nextSuffix[v.Login]))
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO lmsapp.user_invitations(organization_id,user_id,created_by,user_revision,token_hash,expires_at)
				SELECT organization_id,id,$2,security_revision,$3,$4 FROM lmsapp.users WHERE id=$1`, id, p.UserID, hashes[i], expires)
		}
		if err != nil {
			status := dbStatus(err)
			if status == 409 || errors.Is(err, user.ErrBulkLoginUnavailable) {
				adminapi.JSON(w, 409, importReport{Count: len(rows), Errors: []rowError{{row.Line, "Превышен лимит сотрудников или почта уже используется. Ни одна строка не импортирована."}}})
			} else {
				adminapi.Error(w, status, fmt.Sprintf("Не удалось импортировать строку %d.", row.Line))
			}
			return
		}
		nextSuffix[v.Login] = suffix
		report.UserIDs = append(report.UserIDs, id)
		report.Invitations = append(report.Invitations, importInvitation{
			FirstName: v.FirstName, LastName: v.LastName, Login: login,
			AcceptPath: "/invite#token=" + tokens[i], ExpiresAt: expires,
		})
	}
	if err = tx.Commit(ctx); err != nil {
		adminapi.Error(w, dbStatus(err), "could not import users")
		return
	}
	report.Valid = true
	report.Imported = len(rows)
	adminapi.JSON(w, 201, report)
}
