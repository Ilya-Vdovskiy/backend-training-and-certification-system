package operations

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

func TestArchiveMediaRequiresRegularFileAndReturnsItsDigest(t *testing.T) {
	root := t.TempDir()
	data := []byte("Published employee handbook")
	key := uuid.NewString()
	if err := os.WriteFile(filepath.Join(root, key), data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	z := zip.NewWriter(new(bytes.Buffer))
	digest, err := archiveMedia(ctx, z, root, key)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(data)
	if digest != hex.EncodeToString(want[:]) {
		t.Fatalf("archive digest = %s, want %x", digest, want)
	}
	if _, err := archiveMedia(ctx, z, root, uuid.NewString()); !errors.Is(err, errIncompleteExport) {
		t.Fatalf("export with missing file = %v, want incomplete export", err)
	}
	link := uuid.NewString()
	if err := os.Symlink(key, filepath.Join(root, link)); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveMedia(ctx, z, root, link); !errors.Is(err, errIncompleteExport) {
		t.Fatalf("export with linked file = %v, want incomplete export", err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

type exportTestPool struct {
	pool.TransactionalPool
}

func (exportTestPool) Begin(context.Context) (pool.Tx, error) { return exportTestTx{}, nil }

type exportTestTx struct {
	pool.Tx
}

func (exportTestTx) Exec(context.Context, string, ...any) (pool.CommandTag, error) {
	return nil, nil
}

func (exportTestTx) Query(_ context.Context, query string, _ ...any) (pool.Rows, error) {
	switch {
	case strings.Contains(query, "information_schema.columns"):
		return &exportTestRows{tables: []string{"courses"}}, nil
	case strings.Contains(query, "FOR SHARE"):
		return &exportTestRows{}, nil
	default:
		return nil, errors.New("simulated failure while reading export data")
	}
}

func (exportTestTx) Rollback(context.Context) error { return nil }

type exportTestRows struct {
	tables []string
}

func (r *exportTestRows) Next() bool { return len(r.tables) > 0 }
func (r *exportTestRows) Close()     {}
func (r *exportTestRows) Err() error { return nil }

func (r *exportTestRows) Scan(dest ...any) error {
	*dest[0].(*string) = r.tables[0]
	r.tables = r.tables[1:]
	return nil
}

func TestExportFailureDoesNotReturnPartialZIP(t *testing.T) {
	root := t.TempDir()
	t.Setenv("EXPORT_STAGING_PATH", root)
	h := New(exportTestPool{}, "")
	req := httptest.NewRequest(http.MethodGet, "/admin/organization/export.zip", nil)
	ctx := coreauth.WithPrincipal(req.Context(), coreauth.Principal{Role: "owner", OrganizationID: uuid.New()})
	w := httptest.NewRecorder()
	h.export(w, req.WithContext(ctx))
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Header().Get("Content-Type"), "application/zip") {
		t.Fatalf("failed export unexpectedly emitted an archive, status=%d type=%q", w.Code, w.Header().Get("Content-Type"))
	}
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 0 {
		t.Fatalf("staging directory after failed export = %v, %v", files, err)
	}
}
