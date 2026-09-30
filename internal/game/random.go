package game

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"reflect"
	"strings"
)

const (
	RandomAlgorithmVersion = "pcg-xsh-rr-64-32-v1"
	maxCheckDice           = 100
	pcgMultiplier          = uint64(6364136223846793005)
	pcgIncrement           = uint64(1442695040888963407)
)

type RollDisclosure string

const (
	RollDisclosurePublic RollDisclosure = "public"
	RollDisclosureHidden RollDisclosure = "hidden"
)

type RollSelection string

const (
	RollSelectionSum     RollSelection = "sum"
	RollSelectionHighest RollSelection = "highest"
	RollSelectionLowest  RollSelection = "lowest"
)

type CheckOperator string

const (
	CheckGreaterThanOrEqual CheckOperator = "gte"
	CheckGreaterThan        CheckOperator = "gt"
	CheckEqual              CheckOperator = "eq"
	CheckLessThanOrEqual    CheckOperator = "lte"
	CheckLessThan           CheckOperator = "lt"
)

type RandomDraw struct {
	Sides uint32 `json:"sides"`
	Value uint32 `json:"value"`
}

type RuleModifier struct {
	Source string `json:"source"`
	Value  int64  `json:"value"`
}

type CheckSpec struct {
	RuleID     string         `json:"rule_id"`
	DiceSides  []uint32       `json:"dice_sides"`
	Selection  RollSelection  `json:"selection"`
	Modifiers  []RuleModifier `json:"modifiers,omitempty"`
	Target     int64          `json:"target"`
	Operator   CheckOperator  `json:"operator"`
	Disclosure RollDisclosure `json:"disclosure"`
}

type CheckResult struct {
	RuleID    string         `json:"rule_id"`
	Dice      []RandomDraw   `json:"dice"`
	Selection RollSelection  `json:"selection"`
	Modifiers []RuleModifier `json:"modifiers,omitempty"`
	Target    int64          `json:"target"`
	Operator  CheckOperator  `json:"operator"`
	Total     int64          `json:"total"`
	Passed    bool           `json:"passed"`
}

// RandomEvent is private engine audit data persisted with saves, not MCP history.
type RandomEvent struct {
	ActionNumber uint64         `json:"action_number"`
	Algorithm    string         `json:"algorithm"`
	Result       CheckResult    `json:"result"`
	Disclosure   RollDisclosure `json:"disclosure"`
}

type randomStream struct {
	algorithm string
	seed      uint64
	state     uint64
}

func newRandomStream() (randomStream, error) {
	var seedBytes [8]byte
	if _, err := cryptorand.Read(seedBytes[:]); err != nil {
		return randomStream{}, fmt.Errorf("seed game random stream: %w", err)
	}
	return newRandomStreamFromSeed(binary.LittleEndian.Uint64(seedBytes[:])), nil
}

func newRandomStreamFromSeed(seed uint64) randomStream {
	stream := randomStream{algorithm: RandomAlgorithmVersion, seed: seed}
	stream.nextUint32()
	stream.state += seed
	stream.nextUint32()
	return stream
}

func (stream *randomStream) nextUint32() uint32 {
	previous := stream.state
	stream.state = previous*pcgMultiplier + pcgIncrement
	xorShifted := uint32(((previous >> 18) ^ previous) >> 27)
	rotation := int(previous >> 59)
	return bits.RotateLeft32(xorShifted, -rotation)
}

func (stream *randomStream) die(sides uint32) (uint32, error) {
	if sides == 0 {
		return 0, errors.New("die must have at least one side")
	}
	threshold := -sides % sides
	for {
		value := stream.nextUint32()
		if value >= threshold {
			return value%sides + 1, nil
		}
	}
}

func (instance *gameInstance) resolveCheck(spec CheckSpec) (CheckResult, RandomEvent, error) {
	modifierTotal, err := validateCheckSpec(spec)
	if err != nil {
		return CheckResult{}, RandomEvent{}, err
	}

	result := CheckResult{
		RuleID:    spec.RuleID,
		Dice:      make([]RandomDraw, 0, len(spec.DiceSides)),
		Selection: spec.Selection,
		Modifiers: append([]RuleModifier(nil), spec.Modifiers...),
		Target:    spec.Target,
		Operator:  spec.Operator,
	}
	var selected int64
	for index, sides := range spec.DiceSides {
		value, err := instance.random.die(sides)
		if err != nil {
			return CheckResult{}, RandomEvent{}, err
		}
		result.Dice = append(result.Dice, RandomDraw{Sides: sides, Value: value})
		roll := int64(value)
		switch {
		case index == 0 || spec.Selection == RollSelectionSum:
			selected += roll
		case spec.Selection == RollSelectionHighest && roll > selected:
			selected = roll
		case spec.Selection == RollSelectionLowest && roll < selected:
			selected = roll
		}
	}
	result.Total = selected + modifierTotal
	result.Passed = compareCheck(result.Total, result.Target, result.Operator)
	event := RandomEvent{Algorithm: RandomAlgorithmVersion, Result: cloneCheckResult(result), Disclosure: spec.Disclosure}
	if spec.Disclosure == RollDisclosurePublic {
		return result, event, nil
	}
	return CheckResult{}, event, nil
}

func validateCheckSpec(spec CheckSpec) (int64, error) {
	if strings.TrimSpace(spec.RuleID) == "" {
		return 0, errors.New("check rule ID is required")
	}
	if len(spec.DiceSides) == 0 || len(spec.DiceSides) > maxCheckDice {
		return 0, fmt.Errorf("check must define between 1 and %d dice", maxCheckDice)
	}
	for _, sides := range spec.DiceSides {
		if sides == 0 {
			return 0, errors.New("check die must have at least one side")
		}
	}
	if spec.Selection != RollSelectionSum && spec.Selection != RollSelectionHighest && spec.Selection != RollSelectionLowest {
		return 0, errors.New("check has an unsupported roll selection")
	}
	if !validCheckOperator(spec.Operator) {
		return 0, errors.New("check has an unsupported comparison operator")
	}
	if spec.Disclosure != RollDisclosurePublic && spec.Disclosure != RollDisclosureHidden {
		return 0, errors.New("check has an unsupported disclosure policy")
	}
	var modifierTotal int64
	for _, modifier := range spec.Modifiers {
		if strings.TrimSpace(modifier.Source) == "" {
			return 0, errors.New("check modifier source is required")
		}
		if (modifier.Value > 0 && modifierTotal > math.MaxInt64-modifier.Value) ||
			(modifier.Value < 0 && modifierTotal < math.MinInt64-modifier.Value) {
			return 0, errors.New("check modifier total overflows int64")
		}
		modifierTotal += modifier.Value
	}
	var maxRoll int64
	if spec.Selection == RollSelectionSum {
		for _, sides := range spec.DiceSides {
			maxRoll += int64(sides)
		}
	} else {
		for _, sides := range spec.DiceSides {
			if int64(sides) > maxRoll {
				maxRoll = int64(sides)
			}
		}
	}
	if modifierTotal > math.MaxInt64-maxRoll {
		return 0, errors.New("check total could overflow int64")
	}
	return modifierTotal, nil
}

func validateCheckResult(result CheckResult) error {
	if len(result.Dice) == 0 || len(result.Dice) > maxCheckDice {
		return errors.New("check result has an invalid number of dice")
	}
	diceSides := make([]uint32, len(result.Dice))
	for index, die := range result.Dice {
		if die.Sides == 0 || die.Value == 0 || die.Value > die.Sides {
			return errors.New("check result contains an invalid die value")
		}
		diceSides[index] = die.Sides
	}
	spec := CheckSpec{
		RuleID:     result.RuleID,
		DiceSides:  diceSides,
		Selection:  result.Selection,
		Modifiers:  result.Modifiers,
		Target:     result.Target,
		Operator:   result.Operator,
		Disclosure: RollDisclosurePublic,
	}
	modifierTotal, err := validateCheckSpec(spec)
	if err != nil {
		return err
	}
	var selected int64
	for index, die := range result.Dice {
		roll := int64(die.Value)
		switch {
		case index == 0 || result.Selection == RollSelectionSum:
			selected += roll
		case result.Selection == RollSelectionHighest && roll > selected:
			selected = roll
		case result.Selection == RollSelectionLowest && roll < selected:
			selected = roll
		}
	}
	if result.Total != selected+modifierTotal || result.Passed != compareCheck(result.Total, result.Target, result.Operator) {
		return errors.New("check result does not match its recorded dice and rules")
	}
	return nil
}

func validCheckOperator(operator CheckOperator) bool {
	switch operator {
	case CheckGreaterThanOrEqual, CheckGreaterThan, CheckEqual, CheckLessThanOrEqual, CheckLessThan:
		return true
	default:
		return false
	}
}

func compareCheck(total, target int64, operator CheckOperator) bool {
	switch operator {
	case CheckGreaterThanOrEqual:
		return total >= target
	case CheckGreaterThan:
		return total > target
	case CheckEqual:
		return total == target
	case CheckLessThanOrEqual:
		return total <= target
	case CheckLessThan:
		return total < target
	default:
		return false
	}
}

func validateRandomEvents(events []RandomEvent, actions []GameAction) error {
	publicChecks := make(map[uint64][]CheckResult)
	for _, event := range events {
		if event.ActionNumber == 0 || event.ActionNumber > uint64(len(actions)) {
			return errors.New("random event refers to an unknown action")
		}
		if event.Algorithm != RandomAlgorithmVersion {
			return errors.New("random event uses an unsupported algorithm")
		}
		if event.Disclosure != RollDisclosurePublic && event.Disclosure != RollDisclosureHidden {
			return errors.New("random event has an invalid disclosure policy")
		}
		if err := validateCheckResult(event.Result); err != nil {
			return fmt.Errorf("invalid random event: %w", err)
		}
		if event.Disclosure == RollDisclosurePublic {
			publicChecks[event.ActionNumber] = append(publicChecks[event.ActionNumber], cloneCheckResult(event.Result))
		}
	}
	for _, action := range actions {
		if !reflect.DeepEqual(action.Checks, publicChecks[action.ActionNumber]) {
			return fmt.Errorf("action %d public checks do not match random audit data", action.ActionNumber)
		}
	}
	return nil
}

func cloneCheckResult(result CheckResult) CheckResult {
	result.Dice = append([]RandomDraw(nil), result.Dice...)
	result.Modifiers = append([]RuleModifier(nil), result.Modifiers...)
	return result
}

func cloneRandomEvents(events []RandomEvent) []RandomEvent {
	cloned := make([]RandomEvent, len(events))
	for index, event := range events {
		event.Result = cloneCheckResult(event.Result)
		cloned[index] = event
	}
	return cloned
}
