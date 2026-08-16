package claims

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func fixedClock() Clock {
	return func() time.Time { return time.Date(2035, 6, 15, 8, 30, 0, 0, time.UTC) }
}

func setupClaim(t *testing.T) (*Service, Claim) {
	t.Helper()
	service := NewService(fixedClock())
	policy, err := service.RegisterPolicy(Actor{ID: "clerk-1", Role: RolePolicyClerk}, "P-100", "张三", 500_000)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := service.ReportClaim(Actor{ID: "user-1", Role: RoleClaimant}, policy.ID, "车辆追尾", "report-1")
	if err != nil {
		t.Fatal(err)
	}
	return service, claim
}

func requireCode(t *testing.T, err error, code ErrorCode) {
	t.Helper()
	var domain *DomainError
	if !errors.As(err, &domain) || domain.Code != code {
		t.Fatalf("error = %v, want code %s", err, code)
	}
}

func TestClaimWorkflowTracksRolesMaterialsAndClosure(t *testing.T) {
	service, claim := setupClaim(t)
	claim, err := service.AddMaterial(Actor{ID: "user-1", Role: RoleClaimant}, claim.ID, "photos", "现场照片", "sha-a")
	if err != nil {
		t.Fatal(err)
	}
	claim, err = service.AddMaterial(Actor{ID: "adjuster-1", Role: RoleAdjuster}, claim.ID, "photos", "补充照片", "sha-b")
	if err != nil {
		t.Fatal(err)
	}
	if len(claim.Materials) != 2 || claim.Materials[1].Version != 2 || claim.Materials[1].UploadedBy.Role != RoleAdjuster {
		t.Fatalf("unexpected materials: %+v", claim.Materials)
	}
	claim, err = service.RecordInspection(Actor{ID: "adjuster-1", Role: RoleAdjuster}, claim.ID, "责任明确")
	if err != nil {
		t.Fatal(err)
	}
	claim, err = service.Assess(Actor{ID: "adjuster-1", Role: RoleAdjuster}, claim.ID, 120_000, "维修清单")
	if err != nil {
		t.Fatal(err)
	}
	claim, err = service.Decide(Actor{ID: "approver-1", Role: RoleApprover}, claim.ID, true, "")
	if err != nil {
		t.Fatal(err)
	}
	claim, err = service.Close(Actor{ID: "approver-1", Role: RoleApprover}, claim.ID)
	if err != nil {
		t.Fatal(err)
	}
	if claim.State != StateClosed || claim.FinalOutcome != StateApproved || claim.ClosedBy.Role != RoleApprover {
		t.Fatalf("unexpected closure: %+v", claim)
	}
	_, err = service.AddMaterial(Actor{ID: "user-1", Role: RoleClaimant}, claim.ID, "invoice", "发票", "sha-c")
	requireCode(t, err, CodeClosed)
	if got, _ := service.GetClaim(claim.ID); len(got.Audit) != 7 {
		t.Fatalf("audit count = %d, want 7", len(got.Audit))
	}
}

func TestRoleAndTransitionChecksAreAtomic(t *testing.T) {
	service, claim := setupClaim(t)
	_, err := service.Assess(Actor{ID: "adjuster-1", Role: RoleAdjuster}, claim.ID, 100, "过早核定")
	requireCode(t, err, CodeInvalidState)
	_, err = service.RecordInspection(Actor{ID: "approver-1", Role: RoleApprover}, claim.ID, "越权")
	requireCode(t, err, CodeForbidden)
	got, err := service.GetClaim(claim.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != StateReported || got.Inspection != nil || got.Assessment != nil || len(got.Audit) != 1 {
		t.Fatalf("failed operations changed claim: %+v", got)
	}
}

func TestReportIdempotencyAndConflict(t *testing.T) {
	service, first := setupClaim(t)
	second, err := service.ReportClaim(Actor{ID: "user-1", Role: RoleClaimant}, first.PolicyID, "车辆追尾", "report-1")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("ids differ: %s %s", first.ID, second.ID)
	}
	_, err = service.ReportClaim(Actor{ID: "user-1", Role: RoleClaimant}, first.PolicyID, "玻璃破损", "report-1")
	requireCode(t, err, CodeConflict)
}

func TestCoverageLimitDoesNotPartiallyAssess(t *testing.T) {
	service, claim := setupClaim(t)
	claim, err := service.RecordInspection(Actor{ID: "a", Role: RoleAdjuster}, claim.ID, "全损")
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Assess(Actor{ID: "a", Role: RoleAdjuster}, claim.ID, 500_001, "报价")
	requireCode(t, err, CodeCoverageLimit)
	got, _ := service.GetClaim(claim.ID)
	if got.State != StateInspected || got.Assessment != nil {
		t.Fatalf("partial assessment: %+v", got)
	}
}

func TestListClaimsStablePaginationAndFiltering(t *testing.T) {
	service := NewService(fixedClock())
	policy, _ := service.RegisterPolicy(Actor{ID: "c", Role: RolePolicyClerk}, "P", "李四", 1000)
	for i := 0; i < 3; i++ {
		if _, err := service.ReportClaim(Actor{ID: "u", Role: RoleClaimant}, policy.ID, fmt.Sprintf("事故-%d", i), fmt.Sprintf("key-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	first, err := service.ListClaims(StateReported, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.ListClaims(StateReported, first.NextCursor, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Claims) != 2 || len(second.Claims) != 1 || first.Claims[1].ID >= second.Claims[0].ID {
		t.Fatalf("bad pages: %+v %+v", first, second)
	}
}

func TestConcurrentMaterialVersionsRemainUnique(t *testing.T) {
	service, claim := setupClaim(t)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := service.AddMaterial(Actor{ID: "a", Role: RoleAdjuster}, claim.ID, "invoice", fmt.Sprintf("发票-%d", i), fmt.Sprintf("sha-%d", i))
			if err != nil {
				t.Errorf("add material: %v", err)
			}
		}(i)
	}
	wg.Wait()
	got, _ := service.GetClaim(claim.ID)
	seen := make(map[int]bool)
	for _, material := range got.Materials {
		seen[material.Version] = true
	}
	for version := 1; version <= 12; version++ {
		if !seen[version] {
			t.Fatalf("missing material version %d", version)
		}
	}
}

func TestSnapshotsIsolateAuditDetailsAndUseInjectedClock(t *testing.T) {
	service, claim := setupClaim(t)
	wantTime := fixedClock()()
	if !claim.Audit[0].At.Equal(wantTime) {
		t.Fatalf("audit time = %s, want %s", claim.Audit[0].At, wantTime)
	}
	claim.Audit[0].Details["request_key"] = "changed"
	got, err := service.GetClaim(claim.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Audit[0].Details["request_key"] != "report-1" {
		t.Fatalf("returned audit map changed stored state: %+v", got.Audit[0].Details)
	}
}

func TestAlternateRoleOperationsStillRequireActorIdentity(t *testing.T) {
	service, claim := setupClaim(t)
	_, err := service.AddMaterial(Actor{Role: RoleAdjuster}, claim.ID, "invoice", "发票", "sha")
	requireCode(t, err, CodeInvalid)
	result, err := service.ListClaims("unknown", "", 10)
	if err == nil || len(result.Claims) != 0 {
		t.Fatalf("invalid state result = %+v, error = %v", result, err)
	}
	requireCode(t, err, CodeInvalid)
}
