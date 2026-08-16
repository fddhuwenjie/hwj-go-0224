package claims

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) http.Handler {
	return &Handler{service: service}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.URL.Path == "/healthz" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	if r.URL.Path == "/policies" && r.Method == http.MethodPost {
		h.registerPolicy(w, r)
		return
	}
	if r.URL.Path == "/claims" {
		switch r.Method {
		case http.MethodPost:
			h.reportClaim(w, r)
		case http.MethodGet:
			h.listClaims(w, r)
		default:
			writeProblem(w, problem(CodeNotFound, "接口不存在"))
		}
		return
	}
	if strings.HasPrefix(r.URL.Path, "/claims/") {
		h.claimRoute(w, r)
		return
	}
	writeProblem(w, problem(CodeNotFound, "接口不存在"))
}

func (h *Handler) registerPolicy(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Number        string `json:"number"`
		Holder        string `json:"holder"`
		CoverageCents int64  `json:"coverage_cents"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeProblem(w, err)
		return
	}
	policy, err := h.service.RegisterPolicy(actorFrom(r), input.Number, input.Holder, input.CoverageCents)
	if err != nil {
		writeProblem(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, policy)
}

func (h *Handler) reportClaim(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PolicyID   string `json:"policy_id"`
		Incident   string `json:"incident"`
		RequestKey string `json:"request_key"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeProblem(w, err)
		return
	}
	claim, err := h.service.ReportClaim(actorFrom(r), input.PolicyID, input.Incident, input.RequestKey)
	if err != nil {
		writeProblem(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, claim)
}

func (h *Handler) listClaims(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			writeProblem(w, problem(CodeInvalid, "limit 必须是整数"))
			return
		}
		limit = parsed
	}
	result, err := h.service.ListClaims(ClaimState(r.URL.Query().Get("state")), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) claimRoute(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/claims/"), "/")
	if len(parts) == 1 && parts[0] != "" && r.Method == http.MethodGet {
		claim, err := h.service.GetClaim(parts[0])
		if err != nil {
			writeProblem(w, err)
			return
		}
		writeJSON(w, http.StatusOK, claim)
		return
	}
	if len(parts) != 2 || parts[0] == "" || r.Method != http.MethodPost {
		writeProblem(w, problem(CodeNotFound, "接口不存在"))
		return
	}
	claimID, action := parts[0], parts[1]
	switch action {
	case "materials":
		var input struct {
			MaterialID string `json:"material_id"`
			Name       string `json:"name"`
			Checksum   string `json:"checksum"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeProblem(w, err)
			return
		}
		claim, err := h.service.AddMaterial(actorFrom(r), claimID, input.MaterialID, input.Name, input.Checksum)
		h.writeClaim(w, claim, err)
	case "inspection":
		var input struct {
			Conclusion string `json:"conclusion"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeProblem(w, err)
			return
		}
		claim, err := h.service.RecordInspection(actorFrom(r), claimID, input.Conclusion)
		h.writeClaim(w, claim, err)
	case "assessment":
		var input struct {
			AmountCents int64  `json:"amount_cents"`
			Basis       string `json:"basis"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeProblem(w, err)
			return
		}
		claim, err := h.service.Assess(actorFrom(r), claimID, input.AmountCents, input.Basis)
		h.writeClaim(w, claim, err)
	case "decision":
		var input struct {
			Approved bool   `json:"approved"`
			Reason   string `json:"reason"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeProblem(w, err)
			return
		}
		claim, err := h.service.Decide(actorFrom(r), claimID, input.Approved, input.Reason)
		h.writeClaim(w, claim, err)
	case "close":
		var input struct{}
		if err := decodeJSON(w, r, &input); err != nil {
			writeProblem(w, err)
			return
		}
		claim, err := h.service.Close(actorFrom(r), claimID)
		h.writeClaim(w, claim, err)
	default:
		writeProblem(w, problem(CodeNotFound, "接口不存在"))
	}
}

func (h *Handler) writeClaim(w http.ResponseWriter, claim Claim, err error) {
	if err != nil {
		writeProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, claim)
}

func actorFrom(r *http.Request) Actor {
	return Actor{ID: strings.TrimSpace(r.Header.Get("X-Actor-ID")), Role: Role(strings.TrimSpace(r.Header.Get("X-Actor-Role")))}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return problem(CodeInvalid, "请求体不是合法 JSON 或包含未知字段")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return problem(CodeInvalid, "请求体只能包含一个 JSON 值")
	}
	return nil
}

func writeProblem(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code, message := ErrorCode("internal"), "内部错误"
	var domain *DomainError
	if errors.As(err, &domain) {
		code, message = domain.Code, domain.Message
		switch domain.Code {
		case CodeInvalid:
			status = http.StatusBadRequest
		case CodeForbidden:
			status = http.StatusForbidden
		case CodeNotFound:
			status = http.StatusNotFound
		case CodeConflict, CodeClosed, CodeInvalidState, CodeCoverageLimit:
			status = http.StatusConflict
		}
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
