package teamcity

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/dghubble/sling"
)

func TestStepConditionsRoundTrip(t *testing.T) {
	mainBranch, empty := "main", ""
	conditions := []StepCondition{
		{Parameter: "teamcity.build.branch", Operator: "equals", Value: &mainBranch},
		{Parameter: "env.RELEASE_TAG", Operator: "not-exists"},
		{Parameter: "env.OPTIONAL", Operator: "does-not-equal", Value: &empty},
	}
	const wire = `[["EQUALS","teamcity.build.branch","main"],["NOT_EXISTS","env.RELEASE_TAG",null],["DOES_NOT_EQUAL","env.OPTIONAL",""]]`

	commandLine, err := NewStepCommandLineScript("release", "echo release")
	if err != nil {
		t.Fatal(err)
	}
	commandLine.Conditions = conditions
	powershell, err := NewStepPowershellCode("release", "Write-Host release")
	if err != nil {
		t.Fatal(err)
	}
	powershell.Conditions = conditions

	for _, step := range []Step{commandLine, powershell} {
		t.Run(step.Type(), func(t *testing.T) {
			data, err := json.Marshal(step)
			if err != nil {
				t.Fatal(err)
			}
			var payload stepJSON
			if err := json.Unmarshal(data, &payload); err != nil {
				t.Fatal(err)
			}
			if value, _ := payload.Properties.GetOk(stepConditionsProperty); value != wire {
				t.Fatalf("condition property = %q, want %q", value, wire)
			}

			var decoded Step
			if err := stepReadingFunc(data, &decoded); err != nil {
				t.Fatal(err)
			}
			var got []StepCondition
			switch step := decoded.(type) {
			case *StepCommandLine:
				got = step.Conditions
				step.Conditions = nil
			case *StepPowershell:
				got = step.Conditions
				step.Conditions = nil
			}
			if !reflect.DeepEqual(got, conditions) {
				t.Fatalf("conditions = %#v, want %#v", got, conditions)
			}
			if _, exists := decoded.serializable().Properties.GetOk(stepConditionsProperty); exists {
				t.Fatal("condition property still present after clearing conditions")
			}
		})
	}
}

func TestStepDecoderRejectsMalformedConditions(t *testing.T) {
	for _, runner := range []string{StepTypeCommandLine, StepTypePowershell} {
		t.Run(runner, func(t *testing.T) {
			data := fmt.Sprintf(`{"id":"RUNNER_1","type":%q,"properties":{"property":[{"name":"teamcity.step.conditions","value":"[[\"EXISTS\",\"env.FLAG\"]]"}]}}`, runner)
			var step Step
			if err := stepReadingFunc([]byte(data), &step); err == nil {
				t.Fatal("expected malformed condition tuple to fail decoding")
			}
		})
	}
}

func TestBuildReadsReportMalformedConditions(t *testing.T) {
	for _, runner := range []string{StepTypeCommandLine, StepTypePowershell} {
		t.Run(runner, func(t *testing.T) {
			stepList := fmt.Sprintf(`{"count":2,"step":[{"id":"UNKNOWN","type":"dotnet.cli"},{"id":"BROKEN","type":%q,"properties":{"property":[{"name":"teamcity.step.conditions","value":"[[\"EXISTS\",\"env.FLAG\"]]"}]}}]}`, runner)
			build := `{"id":"Build","parameters":{},"vcs-root-entries":{},"steps":` + stepList + `}`
			client := &http.Client{Transport: conditionTestTransport(func(req *http.Request) (*http.Response, error) {
				payload := build
				if strings.HasSuffix(req.URL.Path, "/steps/") {
					payload = stepList
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})}
			service := newBuildTypeService(sling.New().Base("http://teamcity.test/").Client(client), client)

			if _, err := service.GetSteps("Build"); err == nil || !strings.Contains(err.Error(), `build step "BROKEN": invalid teamcity.step.conditions tuple`) {
				t.Errorf("GetSteps error = %v, want malformed condition error for BROKEN", err)
			}
			if _, err := service.GetByID("Build"); err == nil || !strings.Contains(err.Error(), `build step "BROKEN": invalid teamcity.step.conditions tuple`) {
				t.Errorf("GetByID error = %v, want malformed condition error for BROKEN", err)
			}
		})
	}
}

type conditionTestTransport func(*http.Request) (*http.Response, error)

func (f conditionTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
