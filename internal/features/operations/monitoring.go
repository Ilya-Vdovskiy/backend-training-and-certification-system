package operations

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
)

func (h *Handler) Probe() map[string]float64 {
	v := map[string]float64{"lms_db_probe_success": 0, "lms_jobs_blocked": 0, "lms_audit_incomplete_events": 0, "lms_disk_available_bytes": 0, "lms_disk_total_bytes": 0, "lms_backup_last_success_timestamp_seconds": 0, "lms_backup_last_restore_test_timestamp_seconds": 0}
	ctx, cancel := context.WithTimeout(context.Background(), h.db.OpTimeout())
	defer cancel()
	var ready int
	if h.db.QueryRow(ctx, `SELECT 1`).Scan(&ready) == nil {
		v["lms_db_probe_success"] = 1
	}
	var blocked, incomplete int
	if h.db.QueryRow(ctx, `SELECT count(*) FROM lmsapp.workforce_enrollment_steps WHERE status='blocked' AND available_at<=NOW()`).Scan(&blocked) == nil {
		v["lms_jobs_blocked"] = float64(blocked)
	}
	if h.db.QueryRow(ctx, `SELECT count(*) FROM lmsapp.audit_events a WHERE a.event_type='started' AND a.created_at<NOW()-interval '10 minutes' AND NOT EXISTS(SELECT 1 FROM lmsapp.audit_events done WHERE done.request_id=a.request_id AND done.event_type='finished')`).Scan(&incomplete) == nil {
		v["lms_audit_incomplete_events"] = float64(incomplete)
	}
	root := os.Getenv("MEDIA_STORAGE_PATH")
	if root == "" {
		root = "./out/uploads"
	}
	var disk syscall.Statfs_t
	if syscall.Statfs(root, &disk) == nil {
		v["lms_disk_available_bytes"] = float64(disk.Bavail) * float64(disk.Bsize)
		v["lms_disk_total_bytes"] = float64(disk.Blocks) * float64(disk.Bsize)
	}
	path := os.Getenv("OPERATIONS_STATUS_PATH")
	if path != "" {
		if info, e := os.Stat(path); e == nil && info.Mode().IsRegular() && info.Size() < 65536 {
			if raw, e := os.ReadFile(path); e == nil {
				var status struct {
					Success float64 `json:"last_success_unix"`
					Restore float64 `json:"last_restore_test_unix"`
				}
				if json.Unmarshal(raw, &status) == nil {
					v["lms_backup_last_success_timestamp_seconds"] = status.Success
					v["lms_backup_last_restore_test_timestamp_seconds"] = status.Restore
				}
			}
		}
	}
	return v
}

type Alert struct {
	Fingerprint  string            `json:"fingerprint"`
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     time.Time         `json:"startsAt"`
	EndsAt       time.Time         `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL,omitempty"`
}

func validAlertFields(values map[string]string) bool {
	if len(values) > 30 {
		return false
	}
	for key, value := range values {
		if len(key) > 80 || len(value) > 2000 {
			return false
		}
	}
	return true
}
func (h *Handler) receiveAlerts(w http.ResponseWriter, r *http.Request) {
	if len(h.token) < 32 || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")), []byte(h.token)) != 1 {
		adminapi.Error(w, 404, "not found")
		return
	}
	// Alertmanager adds transport metadata whose fields are not business input.
	var in struct {
		Status            string            `json:"status"`
		Alerts            []Alert           `json:"alerts"`
		Version           string            `json:"version"`
		GroupKey          string            `json:"groupKey"`
		TruncatedAlerts   int               `json:"truncatedAlerts"`
		Receiver          string            `json:"receiver"`
		GroupLabels       map[string]string `json:"groupLabels"`
		CommonLabels      map[string]string `json:"commonLabels"`
		CommonAnnotations map[string]string `json:"commonAnnotations"`
		ExternalURL       string            `json:"externalURL"`
	}
	if adminapi.Decode(r, &in) != nil || len(in.Alerts) > 100 {
		adminapi.Error(w, 400, "invalid alert batch")
		return
	}
	for _, a := range in.Alerts {
		if len(a.Fingerprint) < 1 || len(a.Fingerprint) > 100 || a.Status != "firing" && a.Status != "resolved" || a.StartsAt.IsZero() || !validAlertFields(a.Labels) || !validAlertFields(a.Annotations) {
			adminapi.Error(w, 400, "invalid alert")
			return
		}
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	for _, a := range in.Alerts {
		labels, _ := json.Marshal(a.Labels)
		annotations, _ := json.Marshal(a.Annotations)
		var end any
		if !a.EndsAt.IsZero() {
			end = a.EndsAt
		}
		if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.operations_alerts(fingerprint,status,labels,annotations,started_at,ended_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(fingerprint) DO UPDATE SET status=EXCLUDED.status,labels=EXCLUDED.labels,annotations=EXCLUDED.annotations,started_at=EXCLUDED.started_at,ended_at=EXCLUDED.ended_at,updated_at=NOW()`, a.Fingerprint, a.Status, labels, annotations, a.StartsAt, end); err != nil {
			databaseError(w, err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) alerts(w http.ResponseWriter, r *http.Request) {
	if _, ok := platform(r); !ok {
		adminapi.Error(w, 403, "platform access required")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	rows, err := h.db.Query(ctx, `SELECT jsonb_build_object('fingerprint',fingerprint,'status',status,'labels',labels,'annotations',annotations,'started_at',started_at,'ended_at',ended_at,'updated_at',updated_at) FROM lmsapp.operations_alerts ORDER BY (status='firing') DESC,updated_at DESC LIMIT 100`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			databaseError(w, err)
			return
		}
		items = append(items, json.RawMessage(raw))
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": items, "metrics": h.Probe()})
}
