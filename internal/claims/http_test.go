package claims

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func request(t *testing.T, handler http.Handler, method, path, body, actorID string, role Role) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Actor-ID", actorID)
	req.Header.Set("X-Actor-Role", string(role))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func TestHTTPWorkflowAndErrorMapping(t *testing.T) {
	handler := NewHandler(NewService(fixedClock()))
	policyResponse := request(t, handler, http.MethodPost, "/policies", `{"number":"P-HTTP","holder":"王五","coverage_cents":90000}`, "clerk", RolePolicyClerk)
	if policyResponse.Code != http.StatusCreated {
		t.Fatalf("policy status=%d body=%s", policyResponse.Code, policyResponse.Body.String())
	}
	var policy PolicySummary
	if err := json.Unmarshal(policyResponse.Body.Bytes(), &policy); err != nil {
		t.Fatal(err)
	}
	claimResponse := request(t, handler, http.MethodPost, "/claims", `{"policy_id":"`+policy.ID+`","incident":"水管破裂","request_key":"http-1"}`, "user", RoleClaimant)
	if claimResponse.Code != http.StatusCreated {
		t.Fatalf("claim status=%d body=%s", claimResponse.Code, claimResponse.Body.String())
	}
	var claim Claim
	if err := json.Unmarshal(claimResponse.Body.Bytes(), &claim); err != nil {
		t.Fatal(err)
	}
	denied := request(t, handler, http.MethodPost, "/claims/"+claim.ID+"/inspection", `{"conclusion":"已核实"}`, "user", RoleClaimant)
	if denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), string(CodeForbidden)) {
		t.Fatalf("denied status=%d body=%s", denied.Code, denied.Body.String())
	}
	inspection := request(t, handler, http.MethodPost, "/claims/"+claim.ID+"/inspection", `{"conclusion":"已核实"}`, "a", RoleAdjuster)
	if inspection.Code != http.StatusOK {
		t.Fatalf("inspection=%d body=%s", inspection.Code, inspection.Body.String())
	}
}

func TestHTTPRejectsUnknownAndTrailingJSON(t *testing.T) {
	handler := NewHandler(NewService(fixedClock()))
	unknown := request(t, handler, http.MethodPost, "/policies", `{"number":"P","holder":"甲","coverage_cents":1,"extra":true}`, "c", RolePolicyClerk)
	if unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown status=%d", unknown.Code)
	}
	trailing := request(t, handler, http.MethodPost, "/policies", `{"number":"P","holder":"甲","coverage_cents":1} {}`, "c", RolePolicyClerk)
	if trailing.Code != http.StatusBadRequest {
		t.Fatalf("trailing status=%d", trailing.Code)
	}
}

func TestHTTPListDefaultsAndHealth(t *testing.T) {
	handler := NewHandler(NewService(fixedClock()))
	health := request(t, handler, http.MethodGet, "/healthz", "", "", "")
	if health.Code != http.StatusOK {
		t.Fatalf("health status=%d", health.Code)
	}
	list := request(t, handler, http.MethodGet, "/claims?limit=101", "", "", "")
	if list.Code != http.StatusBadRequest || !strings.Contains(list.Body.String(), string(CodeInvalid)) {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
}
