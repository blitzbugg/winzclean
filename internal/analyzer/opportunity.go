package analyzer

import "time"

type CleanupMethod string

const (
	MethodManualReview CleanupMethod = "manual-review"
	MethodToolManaged  CleanupMethod = "tool-managed"
	MethodAppManaged   CleanupMethod = "application-managed"
	MethodWindows      CleanupMethod = "windows-managed"
)

type Opportunity struct {
	Path           string
	Name           string
	RuleID         string
	Category       Category
	Risk           Risk
	LogicalBytes   uint64
	Files          uint64
	Dirs           uint64
	Method         CleanupMethod
	Description    string
	Recommendation string
}

type DiscoveryReport struct {
	Path         string
	GeneratedAt  time.Time
	ScanComplete bool
	Skipped      uint64

	TotalBytes       uint64
	OpportunityBytes uint64
	ProtectedBytes   uint64
	RecognizedBytes  uint64
	UnknownBytes     uint64

	TotalEntries      int
	ProtectedEntries  int
	RecognizedEntries int
	UnknownEntries    int

	Opportunities []Opportunity
}

func (r DiscoveryReport) OpportunityCount() int {
	return len(r.Opportunities)
}

func (r DiscoveryReport) OpportunityPercentage() float64 {
	if r.TotalBytes == 0 {
		return 0
	}

	return float64(r.OpportunityBytes) /
		float64(r.TotalBytes) * 100
}
