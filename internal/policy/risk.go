package policy

type RiskLevel string

const (
	RiskL0 RiskLevel = "L0"
	RiskL1 RiskLevel = "L1"
	RiskL2 RiskLevel = "L2"
	RiskL3 RiskLevel = "L3"
)

type TrustedRiskContext struct {
	Allowlisted       bool
	RollbackVerified  bool
	ScopeVerified     bool
	BlastRadius       string
}

type RiskAssessment struct {
	Level             RiskLevel `json:"level"`
	RequiresApproval  bool      `json:"requires_approval"`
	RequiresPolicy    bool      `json:"requires_policy"`
	ExecutionEnabled  bool      `json:"execution_enabled"`
	Reason            string    `json:"reason"`
}

// AssessTaskRisk is deterministic. L3 is available only when a trusted adapter
// supplies an explicit allowlist, verified rollback and verified single-resource
// scope. This classifier never enables execution; the executor gate is separate.
func AssessTaskRisk(taskType string, trusted TrustedRiskContext) RiskAssessment {
	switch taskType {
	case "diagnostic":
		return RiskAssessment{Level:RiskL0,RequiresApproval:false,RequiresPolicy:true,ExecutionEnabled:false,Reason:"read-only diagnostic; connector execution is not enabled"}
	case "recommendation":
		return RiskAssessment{Level:RiskL1,RequiresApproval:false,RequiresPolicy:true,ExecutionEnabled:false,Reason:"recommendation only; no infrastructure mutation"}
	case "change":
		if trusted.Allowlisted && trusted.RollbackVerified && trusted.ScopeVerified && trusted.BlastRadius=="single-resource" {
			return RiskAssessment{Level:RiskL3,RequiresApproval:false,RequiresPolicy:true,ExecutionEnabled:false,Reason:"trusted low-risk allowlist and rollback checks passed; isolated executor is still unavailable"}
		}
		return RiskAssessment{Level:RiskL2,RequiresApproval:true,RequiresPolicy:true,ExecutionEnabled:false,Reason:"change requires independent human approval and policy evaluation"}
	default:
		return RiskAssessment{Level:RiskL2,RequiresApproval:true,RequiresPolicy:true,ExecutionEnabled:false,Reason:"unknown task type defaults to high-risk review"}
	}
}
