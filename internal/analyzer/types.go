package analyzer

type Category string

const (
	CategoryUnknown     Category = "unknown"
	CategorySystem      Category = "system"
	CategoryApplication Category = "application"
	CategoryCache       Category = "cache"
	CategoryTemporary   Category = "temporary"
	CategoryDependency  Category = "dependency"
	CategoryBuild       Category = "build"
	CategoryUserData    Category = "user-data"
	CategoryRecycleBin  Category = "recycle-bin"
)

type Risk string

const (
	RiskUnknown   Risk = "unknown"
	RiskLow       Risk = "low"
	RiskModerate  Risk = "moderate"
	RiskHigh      Risk = "high"
	RiskProtected Risk = "protected"
)

type Classification struct {
	RuleID      string
	Name        string
	Category    Category
	Risk        Risk
	Description string
	Advice      string
	Recognized  bool
}

type Rule struct {
	ID          string
	Name        string
	Priority    int
	Category    Category
	Risk        Risk
	Description string
	Advice      string
	Match       func(path string, isDir bool) bool
}

func UnknownClassification() Classification {
	return Classification{
		Name:        "Unrecognized storage",
		Category:    CategoryUnknown,
		Risk:        RiskUnknown,
		Description: "No matching storage classification rule.",
		Advice:      "Inspect manually before considering removal.",
		Recognized:  false,
	}
}
