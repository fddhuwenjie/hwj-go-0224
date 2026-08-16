package claims

import "time"

type Role string

const (
	RolePolicyClerk Role = "policy_clerk"
	RoleClaimant    Role = "claimant"
	RoleAdjuster    Role = "adjuster"
	RoleApprover    Role = "approver"
)

type ClaimState string

const (
	StateReported  ClaimState = "reported"
	StateInspected ClaimState = "inspected"
	StateAssessed  ClaimState = "assessed"
	StateApproved  ClaimState = "approved"
	StateRejected  ClaimState = "rejected"
	StateClosed    ClaimState = "closed"
)

type Actor struct {
	ID   string `json:"id"`
	Role Role   `json:"role"`
}

type PolicySummary struct {
	ID            string    `json:"id"`
	Number        string    `json:"number"`
	Holder        string    `json:"holder"`
	CoverageCents int64     `json:"coverage_cents"`
	Active        bool      `json:"active"`
	RegisteredAt  time.Time `json:"registered_at"`
	RegisteredBy  Actor     `json:"registered_by"`
}

type MaterialVersion struct {
	MaterialID string    `json:"material_id"`
	Version    int       `json:"version"`
	Name       string    `json:"name"`
	Checksum   string    `json:"checksum"`
	UploadedAt time.Time `json:"uploaded_at"`
	UploadedBy Actor     `json:"uploaded_by"`
}

type Inspection struct {
	Conclusion string    `json:"conclusion"`
	RecordedAt time.Time `json:"recorded_at"`
	RecordedBy Actor     `json:"recorded_by"`
}

type Assessment struct {
	AmountCents int64     `json:"amount_cents"`
	Basis       string    `json:"basis"`
	RecordedAt  time.Time `json:"recorded_at"`
	RecordedBy  Actor     `json:"recorded_by"`
}

type Decision struct {
	Approved  bool      `json:"approved"`
	Reason    string    `json:"reason,omitempty"`
	DecidedAt time.Time `json:"decided_at"`
	DecidedBy Actor     `json:"decided_by"`
}

type AuditEvent struct {
	Sequence int               `json:"sequence"`
	Type     string            `json:"type"`
	At       time.Time         `json:"at"`
	Actor    Actor             `json:"actor"`
	Details  map[string]string `json:"details,omitempty"`
}

type Claim struct {
	ID           string            `json:"id"`
	PolicyID     string            `json:"policy_id"`
	Incident     string            `json:"incident"`
	State        ClaimState        `json:"state"`
	FinalOutcome ClaimState        `json:"final_outcome,omitempty"`
	ReportedAt   time.Time         `json:"reported_at"`
	ReportedBy   Actor             `json:"reported_by"`
	Materials    []MaterialVersion `json:"materials"`
	Inspection   *Inspection       `json:"inspection,omitempty"`
	Assessment   *Assessment       `json:"assessment,omitempty"`
	Decision     *Decision         `json:"decision,omitempty"`
	ClosedAt     *time.Time        `json:"closed_at,omitempty"`
	ClosedBy     *Actor            `json:"closed_by,omitempty"`
	Audit        []AuditEvent      `json:"audit"`
}

type ListResult struct {
	Claims     []Claim `json:"claims"`
	NextCursor string  `json:"next_cursor,omitempty"`
}
