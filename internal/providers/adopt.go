package providers

// Candidate is an owner object that looks like a declared one: same content
// or same name. Nothing changes until the owner picks Adopt or Replace.
type Candidate struct {
	DeclaredKey string `json:"declaredKey"`
	TargetKey   string `json:"targetKey"`
	TargetName  string `json:"targetName"`
	Type        string `json:"type"`
	Match       string `json:"match"` // sameContent | sameName
	UsedBy      int    `json:"usedBy"`
}
