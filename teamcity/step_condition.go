package teamcity

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const stepConditionsProperty = "teamcity.step.conditions"

var errInvalidStepConditions = errors.New("invalid " + stepConditionsProperty)

// StepConditionOperators lists the supported operators for build step conditions.
var StepConditionOperators = []string{
	"exists",
	"not-exists",
	"equals",
	"does-not-equal",
	"more-than",
	"no-more-than",
	"less-than",
	"no-less-than",
	"starts-with",
	"contains",
	"does-not-contain",
	"ends-with",
	"matches",
	"does-not-match",
	"ver-more-than",
	"ver-no-more-than",
	"ver-less-than",
	"ver-no-less-than",
}

// StepCondition tests a build parameter before a step is allowed to run.
// Operator uses TeamCity's requirement names, such as "equals" or "not-exists".
// Value is nil for operators without an operand.
type StepCondition struct {
	Parameter string
	Operator  string
	Value     *string
}

func writeStepConditions(props *Properties, conditions []StepCondition) {
	if len(conditions) == 0 {
		return
	}

	tuples := make([][3]*string, len(conditions))
	for i, condition := range conditions {
		operator := strings.ToUpper(strings.ReplaceAll(condition.Operator, "-", "_"))
		parameter := condition.Parameter
		tuples[i] = [3]*string{&operator, &parameter, condition.Value}
	}
	// Tuples contain only strings and nulls, which always marshal successfully.
	value, _ := json.Marshal(tuples)
	props.AddOrReplaceValue(stepConditionsProperty, string(value))
}

func readStepConditions(props *Properties) ([]StepCondition, error) {
	if props == nil {
		return nil, nil
	}
	value, ok := props.GetOk(stepConditionsProperty)
	if !ok || value == "" {
		return nil, nil
	}

	var tuples [][]*string
	if err := json.Unmarshal([]byte(value), &tuples); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidStepConditions, err)
	}
	var conditions []StepCondition
	for i, tuple := range tuples {
		if len(tuple) != 3 || tuple[0] == nil || tuple[1] == nil {
			return nil, fmt.Errorf("%w tuple at index %d", errInvalidStepConditions, i)
		}
		conditions = append(conditions, StepCondition{
			Operator:  strings.ToLower(strings.ReplaceAll(*tuple[0], "_", "-")),
			Parameter: *tuple[1],
			Value:     tuple[2],
		})
	}
	return conditions, nil
}
