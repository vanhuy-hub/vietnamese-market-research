package orchestrator

// Capabilities is a server-side projection over the small Global Planner
// vocabulary. A capability can enable a fixed workflow, never a tool name,
// arbitrary arguments, or change a scoring profile.
type Capabilities struct {
	Logistics, Infrastructure, Labor, Legal bool
	Limited []string
}

func CompileCapabilities(needs []string) Capabilities {
	var out Capabilities
	seen:=map[string]bool{}
	for _, need:=range needs {
		if seen[need] {continue}
		seen[need]=true
		switch need {
		case "logistics":out.Logistics=true
		case "infrastructure":out.Infrastructure=true
		case "labor","trained_labor":out.Labor=true
		case "legal":out.Legal=true
		case "market","economy","data_coverage":
			// Always included in the baseline advisory report when available.
		case "planning","environment","land","utilities","investment_incentives":
			// No project-level evidence is available in this generic workflow.
			out.Limited=append(out.Limited,need)
		}
	}
	return out
}
