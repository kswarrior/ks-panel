package ports

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/example/ksedge/internal/drivers"
)

type fakePortDriver struct {
	drivers.Driver
	newID string
}

func (f *fakePortDriver) Name() string { return "porttest" }

func (f *fakePortDriver) UpdatePorts(_ context.Context, _ string, _ []drivers.PortAllocation) (string, error) {
	return f.newID, nil
}

func init() { drivers.Register(&fakePortDriver{newID: "new-external-id"}) }

func TestUpdatePortsResponseCarriesNewExternalID(t *testing.T) {
	body := `{"token":"tok","kind":"porttest","name":"box","ports":[{"host":8080,"container":80,"protocol":"tcp"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/edge/ports/update", strings.NewReader(body))
	rec := httptest.NewRecorder()
	Handler("tok").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out Response
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if !out.OK || out.ExternalID != "new-external-id" {
		t.Fatalf("response = %+v, want ok with new-external-id", out)
	}
}
