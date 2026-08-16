package claims

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Clock func() time.Time

type Service struct {
	mu         sync.RWMutex
	now        Clock
	nextPolicy uint64
	nextClaim  uint64
	policies   map[string]PolicySummary
	claims     map[string]*Claim
	reportKeys map[string]reportRecord
}

type reportRecord struct {
	policyID string
	incident string
	claimID  string
}

func NewService(now Clock) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{
		now: now, policies: make(map[string]PolicySummary), claims: make(map[string]*Claim), reportKeys: make(map[string]reportRecord),
	}
}

func (s *Service) RegisterPolicy(actor Actor, number, holder string, coverageCents int64) (PolicySummary, error) {
	if err := requireActor(actor, RolePolicyClerk); err != nil {
		return PolicySummary{}, err
	}
	number, holder = strings.TrimSpace(number), strings.TrimSpace(holder)
	if number == "" || holder == "" || coverageCents <= 0 {
		return PolicySummary{}, problem(CodeInvalid, "保单号、投保人和正数保额均为必填")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, policy := range s.policies {
		if policy.Number == number {
			return PolicySummary{}, problem(CodeConflict, "保单号已存在")
		}
	}
	s.nextPolicy++
	policy := PolicySummary{
		ID: fmt.Sprintf("pol-%06d", s.nextPolicy), Number: number, Holder: holder,
		CoverageCents: coverageCents, Active: true, RegisteredAt: s.now().UTC(), RegisteredBy: actor,
	}
	s.policies[policy.ID] = policy
	return policy, nil
}

func (s *Service) ReportClaim(actor Actor, policyID, incident, requestKey string) (Claim, error) {
	if err := requireActor(actor, RoleClaimant); err != nil {
		return Claim{}, err
	}
	policyID, incident, requestKey = strings.TrimSpace(policyID), strings.TrimSpace(incident), strings.TrimSpace(requestKey)
	if policyID == "" || incident == "" || requestKey == "" {
		return Claim{}, problem(CodeInvalid, "policy_id、incident 和 request_key 均为必填")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	policy, ok := s.policies[policyID]
	if !ok || !policy.Active {
		return Claim{}, problem(CodeNotFound, "有效保单不存在")
	}
	key := actor.ID + "\x00" + requestKey
	if prior, ok := s.reportKeys[key]; ok {
		if prior.policyID != policyID || prior.incident != incident {
			return Claim{}, problem(CodeConflict, "request_key 已用于不同报案")
		}
		return cloneClaim(s.claims[prior.claimID]), nil
	}
	s.nextClaim++
	claim := &Claim{
		ID: fmt.Sprintf("clm-%06d", s.nextClaim), PolicyID: policyID, Incident: incident,
		State: StateReported, ReportedAt: s.now().UTC(), ReportedBy: actor,
	}
	claim.appendAudit("claim_reported", s.now().UTC(), actor, map[string]string{"request_key": requestKey})
	s.claims[claim.ID] = claim
	s.reportKeys[key] = reportRecord{policyID: policyID, incident: incident, claimID: claim.ID}
	return cloneClaim(claim), nil
}

func (s *Service) AddMaterial(actor Actor, claimID, materialID, name, checksum string) (Claim, error) {
	if err := requireAnyActor(actor, RoleClaimant, RoleAdjuster); err != nil {
		return Claim{}, err
	}
	materialID, name, checksum = strings.TrimSpace(materialID), strings.TrimSpace(name), strings.TrimSpace(checksum)
	if materialID == "" || name == "" || checksum == "" {
		return Claim{}, problem(CodeInvalid, "material_id、name 和 checksum 均为必填")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	claim, err := s.mutableClaim(claimID)
	if err != nil {
		return Claim{}, err
	}
	if claim.State == StateApproved || claim.State == StateRejected {
		return Claim{}, problem(CodeInvalidState, "理赔已决策，不再接收材料")
	}
	version := 1
	for _, material := range claim.Materials {
		if material.MaterialID == materialID && material.Version >= version {
			version = material.Version + 1
		}
	}
	material := MaterialVersion{MaterialID: materialID, Version: version, Name: name, Checksum: checksum, UploadedAt: s.now().UTC(), UploadedBy: actor}
	claim.Materials = append(claim.Materials, material)
	claim.appendAudit("material_uploaded", s.now().UTC(), actor, map[string]string{"material_id": materialID, "version": strconv.Itoa(version)})
	return cloneClaim(claim), nil
}

func (s *Service) RecordInspection(actor Actor, claimID, conclusion string) (Claim, error) {
	if err := requireActor(actor, RoleAdjuster); err != nil {
		return Claim{}, err
	}
	conclusion = strings.TrimSpace(conclusion)
	if conclusion == "" {
		return Claim{}, problem(CodeInvalid, "查勘结论不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	claim, err := s.mutableClaim(claimID)
	if err != nil {
		return Claim{}, err
	}
	if claim.State != StateReported {
		return Claim{}, problem(CodeInvalidState, "只有已报案理赔可以登记查勘结论")
	}
	inspection := &Inspection{Conclusion: conclusion, RecordedAt: s.now().UTC(), RecordedBy: actor}
	claim.Inspection = inspection
	claim.State = StateInspected
	claim.appendAudit("inspection_recorded", s.now().UTC(), actor, nil)
	return cloneClaim(claim), nil
}

func (s *Service) Assess(actor Actor, claimID string, amountCents int64, basis string) (Claim, error) {
	if err := requireActor(actor, RoleAdjuster); err != nil {
		return Claim{}, err
	}
	basis = strings.TrimSpace(basis)
	if amountCents <= 0 || basis == "" {
		return Claim{}, problem(CodeInvalid, "核定金额必须为正数且依据不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	claim, err := s.mutableClaim(claimID)
	if err != nil {
		return Claim{}, err
	}
	if claim.State != StateInspected {
		return Claim{}, problem(CodeInvalidState, "只有完成查勘的理赔可以核定金额")
	}
	policy := s.policies[claim.PolicyID]
	if amountCents > policy.CoverageCents {
		return Claim{}, problem(CodeCoverageLimit, "核定金额超过保额")
	}
	assessment := &Assessment{AmountCents: amountCents, Basis: basis, RecordedAt: s.now().UTC(), RecordedBy: actor}
	claim.Assessment = assessment
	claim.State = StateAssessed
	claim.appendAudit("amount_assessed", s.now().UTC(), actor, map[string]string{"amount_cents": strconv.FormatInt(amountCents, 10)})
	return cloneClaim(claim), nil
}

func (s *Service) Decide(actor Actor, claimID string, approved bool, reason string) (Claim, error) {
	if err := requireActor(actor, RoleApprover); err != nil {
		return Claim{}, err
	}
	reason = strings.TrimSpace(reason)
	if !approved && reason == "" {
		return Claim{}, problem(CodeInvalid, "拒绝理赔必须填写原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	claim, err := s.mutableClaim(claimID)
	if err != nil {
		return Claim{}, err
	}
	if claim.State != StateAssessed {
		return Claim{}, problem(CodeInvalidState, "只有完成核定的理赔可以审批")
	}
	claim.Decision = &Decision{Approved: approved, Reason: reason, DecidedAt: s.now().UTC(), DecidedBy: actor}
	if approved {
		claim.State = StateApproved
	} else {
		claim.State = StateRejected
	}
	claim.appendAudit("claim_decided", s.now().UTC(), actor, map[string]string{"approved": strconv.FormatBool(approved)})
	return cloneClaim(claim), nil
}

func (s *Service) Close(actor Actor, claimID string) (Claim, error) {
	if err := requireAnyActor(actor, RoleAdjuster, RoleApprover); err != nil {
		return Claim{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	claim, err := s.mutableClaim(claimID)
	if err != nil {
		return Claim{}, err
	}
	if claim.State != StateApproved && claim.State != StateRejected {
		return Claim{}, problem(CodeInvalidState, "只有已批准或已拒绝的理赔可以结案")
	}
	now := s.now().UTC()
	claim.FinalOutcome = claim.State
	claim.State = StateClosed
	claim.ClosedAt = &now
	closedBy := actor
	claim.ClosedBy = &closedBy
	claim.appendAudit("claim_closed", now, actor, map[string]string{"outcome": string(claim.FinalOutcome)})
	return cloneClaim(claim), nil
}

func (s *Service) GetClaim(claimID string) (Claim, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	claim, ok := s.claims[claimID]
	if !ok {
		return Claim{}, problem(CodeNotFound, "理赔不存在")
	}
	return cloneClaim(claim), nil
}

func (s *Service) ListClaims(state ClaimState, cursor string, limit int) (ListResult, error) {
	if state != "" && state != StateReported && state != StateInspected && state != StateAssessed && state != StateApproved && state != StateRejected && state != StateClosed {
		return ListResult{}, problem(CodeInvalid, "state 不是有效的理赔状态")
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return ListResult{}, problem(CodeInvalid, "limit 必须在 1 到 100 之间")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.claims))
	for id := range s.claims {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	start := sort.SearchStrings(ids, cursor)
	if cursor != "" && start < len(ids) && ids[start] == cursor {
		start++
	}
	end := start + limit
	if end > len(ids) {
		end = len(ids)
	}
	result := ListResult{Claims: make([]Claim, 0, end-start)}
	for _, id := range ids[start:end] {
		claim := s.claims[id]
		if state == "" || claim.State == state {
			result.Claims = append(result.Claims, cloneClaim(claim))
		}
	}
	if end < len(ids) && end > start {
		result.NextCursor = ids[end-1]
	}
	return result, nil
}

func (s *Service) mutableClaim(claimID string) (*Claim, error) {
	claim, ok := s.claims[claimID]
	if !ok {
		return nil, problem(CodeNotFound, "理赔不存在")
	}
	if claim.State == StateClosed {
		return nil, problem(CodeClosed, "已结案理赔不可再改变")
	}
	return claim, nil
}

func requireActor(actor Actor, role Role) error {
	if strings.TrimSpace(actor.ID) == "" || actor.Role == "" {
		return problem(CodeInvalid, "操作者身份和角色不能为空")
	}
	if actor.Role != role {
		return problem(CodeForbidden, "当前角色无权执行此操作")
	}
	return nil
}

func requireAnyActor(actor Actor, roles ...Role) error {
	if strings.TrimSpace(actor.ID) == "" || actor.Role == "" {
		return problem(CodeInvalid, "操作者身份和角色不能为空")
	}
	for _, role := range roles {
		if actor.Role == role {
			return nil
		}
	}
	return problem(CodeForbidden, "当前角色无权执行此操作")
}

func (c *Claim) appendAudit(eventType string, at time.Time, actor Actor, details map[string]string) {
	c.Audit = append(c.Audit, AuditEvent{Sequence: len(c.Audit) + 1, Type: eventType, At: at, Actor: actor, Details: details})
}

func cloneClaim(source *Claim) Claim {
	clone := *source
	clone.Materials = append([]MaterialVersion(nil), source.Materials...)
	clone.Audit = append([]AuditEvent(nil), source.Audit...)
	for index := range clone.Audit {
		if source.Audit[index].Details != nil {
			clone.Audit[index].Details = make(map[string]string, len(source.Audit[index].Details))
			for key, value := range source.Audit[index].Details {
				clone.Audit[index].Details[key] = value
			}
		}
	}
	if source.Inspection != nil {
		value := *source.Inspection
		clone.Inspection = &value
	}
	if source.Assessment != nil {
		value := *source.Assessment
		clone.Assessment = &value
	}
	if source.Decision != nil {
		value := *source.Decision
		clone.Decision = &value
	}
	if source.ClosedAt != nil {
		value := *source.ClosedAt
		clone.ClosedAt = &value
	}
	if source.ClosedBy != nil {
		value := *source.ClosedBy
		clone.ClosedBy = &value
	}
	return clone
}
