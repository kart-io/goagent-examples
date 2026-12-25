package main

import (
	"context"
	"fmt"
	"slices"

	p "github.com/kart-io/goagent-harness/planning"
	"github.com/kart-io/goagent/codec/json"
)

const mediaJSON = "application/json"

// scripted 是离线的规划器、执行器与审查器：不调用模型，只演示 planning 的控制契约。
type scripted struct{}

func scenario() (p.State, p.Config, p.Dependencies, error) {
	cfg := p.Config{
		Version: "example-plan-confirm-v1", Parallelism: 2, ConfirmPlan: true,
		MaxTasks: 8, MaxWaves: 8, MaxReplans: 2, MaxTaskAttempts: 2, MaxGoalRounds: 1,
		MaxArtifactBytes: 1024, MaxArtifactTotalBytes: 8192, MaxStateBytes: 128 * 1024,
		Members: []p.Member{{ID: "local", Version: "v1", ManifestDigest: "example-read-only-v1", EffectClass: "read_only"}},
	}
	goal := p.GoalSpec{
		ID: "station-report", Revision: 1, Objective: "汇总两个站点的计数并出具核对过的报告",
		Scope:        p.Scope{Included: []string{"内嵌的合成站点材料"}},
		Output:       p.OutputProfile{Language: "zh", Format: "json"},
		Criteria:     []p.Criterion{{ID: "complete", Description: "报告总数与已验收的站点计数一致", EvidenceRequired: true}},
		Deliverables: []p.Deliverable{{ID: "report", Description: "站点计数报告", MediaType: mediaJSON}},
	}
	for _, s := range []p.SourceInput{
		{ID: "north", Content: json.RawMessage(`{"station":"north","count":5}`)},
		{ID: "south", Content: json.RawMessage(`{"station":"south","count":7}`)},
	} {
		digest, err := p.SourceDigest(s.Content)
		if err != nil {
			return p.State{}, p.Config{}, p.Dependencies{}, err
		}
		s.Title, s.Origin, s.MediaType, s.Digest = s.ID, "embedded:station-counts", mediaJSON, digest
		goal.Inputs = append(goal.Inputs, s)
	}
	deps := p.Dependencies{Planner: scripted{}, Executor: scripted{}, Reviewer: scripted{}, PlannerVersion: "example-plan-v1", ReviewerVersion: "example-review-v1"}
	return p.State{Goal: goal}, cfg, deps, nil
}

func task(output, instruction string) p.TaskSpec {
	return p.TaskSpec{
		ID: "new:" + output, MemberID: "local", Instruction: instruction,
		Criteria:     []p.Criterion{{ID: "checked", Description: "核对输出值", EvidenceRequired: true}},
		CriterionIDs: []string{"complete"},
		Outputs:      []p.OutputSpec{{Name: output, MediaType: mediaJSON, MaxBytes: 1024}},
	}
}

// Plan 只给出一版计划；被拒绝后不再有修订，运行以未成功告终，用来演示拒绝路径。
func (scripted) Plan(_ context.Context, in p.PlanningInput) (p.PlanDraft, error) {
	if in.Current != nil {
		return p.PlanDraft{}, &p.CandidateError{Reason: "示例规划器没有第二版计划"}
	}
	report := task("report", "汇总已验收的站点计数")
	report.Outputs[0].DeliverableID = "report"
	var tasks []p.TaskSpec
	for _, station := range []string{"north", "south"} {
		extract := task(station, "提取 "+station+" 站点计数")
		extract.GoalInputIDs = []string{station}
		report.DependsOn = append(report.DependsOn, extract.ID)
		report.Inputs = append(report.Inputs, p.InputRef{DependencyID: extract.ID, OutputName: station})
		tasks = append(tasks, extract)
	}
	return p.PlanDraft{Tasks: append(tasks, report)}, nil
}

func count(raw json.RawMessage) (int, error) {
	var v struct {
		Count *int `json:"count"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, err
	}
	if v.Count == nil || *v.Count < 0 {
		return 0, fmt.Errorf("站点计数缺失或为负")
	}
	return *v.Count, nil
}

func atCount(id string) p.EvidenceRef {
	return p.EvidenceRef{SourceID: id, LocatorKind: "json_pointer", Locator: "/count"}
}

func (scripted) Execute(_ context.Context, a p.Assignment) (p.TaskResult, error) {
	out := a.Task.Outputs[0]
	art := p.Artifact{Name: out.Name, MediaType: out.MediaType, DeliverableID: out.DeliverableID}
	var err error
	if out.Name == "report" {
		total := 0
		for _, in := range a.Inputs {
			n, cerr := count(in.Artifact.Content)
			if cerr != nil {
				return p.TaskResult{}, cerr
			}
			total += n
			art.Sources = append(art.Sources, atCount(in.Artifact.ID))
		}
		art.Content, err = json.Marshal(struct {
			Total int `json:"total"`
		}{total})
	} else {
		if len(a.GoalInputs) != 1 {
			return p.TaskResult{}, fmt.Errorf("应只有一个冻结的站点来源")
		}
		src := a.GoalInputs[0]
		n, cerr := count(src.Content)
		if cerr != nil {
			return p.TaskResult{}, cerr
		}
		art.Content, err = json.Marshal(struct {
			Count int `json:"count"`
		}{n})
		art.Sources = []p.EvidenceRef{atCount(src.ID)}
	}
	if err != nil {
		return p.TaskResult{}, err
	}
	return p.TaskResult{TaskID: a.Task.ID, AttemptKey: a.AttemptKey, Outcome: "produced", Artifacts: []p.Artifact{art}}, nil
}

func (scripted) Review(_ context.Context, in p.ReviewInput) (p.Review, error) {
	r := p.Review{SubjectDigest: in.SubjectDigest, Verdict: "accept", Reason: "本地核对通过"}
	if !in.Final {
		art := in.Results[0].Artifacts[0]
		if err := check(*in.Assignment, art); err != nil {
			return p.Review{}, &p.CandidateError{Reason: err.Error()}
		}
		r.Criteria = []p.CriterionResult{{CriterionID: "checked", Status: "pass", EvidenceIDs: []string{art.ID}}}
		return r, nil
	}
	for _, res := range in.Results {
		if art := res.Artifacts[0]; art.DeliverableID == "report" {
			r.Criteria = []p.CriterionResult{{CriterionID: "complete", Status: "pass", EvidenceIDs: []string{art.ID}}}
		}
	}
	return r, nil
}

func check(a p.Assignment, art p.Artifact) error {
	if art.Name == "report" {
		var v struct {
			Total *int `json:"total"`
		}
		if err := json.Unmarshal(art.Content, &v); err != nil || v.Total == nil {
			return fmt.Errorf("报告缺少总数")
		}
		sum := 0
		for _, in := range a.Inputs {
			n, err := count(in.Artifact.Content)
			if err != nil || !slices.ContainsFunc(art.Sources, func(ref p.EvidenceRef) bool { return ref.SourceID == in.Artifact.ID }) {
				return fmt.Errorf("报告没有引用全部已验收的输入")
			}
			sum += n
		}
		if *v.Total != sum {
			return fmt.Errorf("报告总数与引用的计数不符")
		}
		return nil
	}
	if len(a.GoalInputs) != 1 || len(art.Sources) != 1 {
		return fmt.Errorf("提取结果须引用唯一的冻结来源")
	}
	want, err := count(a.GoalInputs[0].Content)
	got, gerr := count(art.Content)
	if err != nil || gerr != nil || want != got || art.Sources[0].SourceID != a.GoalInputs[0].ID {
		return fmt.Errorf("提取结果与所引用的计数不符")
	}
	return nil
}
