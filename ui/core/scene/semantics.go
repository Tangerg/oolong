package scene

import (
	"fmt"
	"image"
)

type Role uint8

const (
	RoleNone Role = iota
	RoleButton
	RoleDialog
	RoleTabList
	RoleTab
	RoleTabPanel
	RoleSlider
	RoleTextBox
	RoleCheckBox
	RoleList
	RoleListItem
	RoleTree
	RoleTreeItem
	RoleTable
	RoleRow
	RoleCell
	RoleForm
	RoleStatus
	RoleProgress
	RoleDocument
	RoleGroup
	RoleHeading
	RoleLink
	RoleMenu
	RoleMenuItem
	roleLimit
)

func (r Role) validate() error {
	if r >= roleLimit {
		return fmt.Errorf("%w: semantic role %d", ErrInvalid, r)
	}
	return nil
}

type SemanticState uint16

// StateFocused and StateDisabled come from the scene. An element that reports them itself is
// refused.
const (
	StateFocused SemanticState = 1 << iota
	StateSelected
	StateOpen
	StateDisabled
	StateReadOnly
	StateRequired
	StateInvalid
	StateBusy
	StateExpanded
	StateChecked
	knownStates SemanticState = 1<<iota - 1
)

func (state SemanticState) Has(flags SemanticState) bool { return flags != 0 && state&flags == flags }

const sceneStates = StateFocused | StateDisabled

type ContentAvailability uint8

const (
	ContentLive ContentAvailability = iota
	ContentVirtualized
	ContentArchived
	ContentRetired
)

type RelationKind uint8

const (
	LabelledBy RelationKind = iota
	DescribedBy
	Controls
)

// Relation points from a node to another attachment.
type Relation struct {
	Kind   RelationKind
	Target Target
}

// validate refuses values an automation client could not interpret.
func (s Semantic) validate() error {
	if err := s.Role.validate(); err != nil {
		return err
	}
	switch {
	case s.State&^knownStates != 0:
		return fmt.Errorf("%w: semantic state %s", ErrInvalid, s.State)
	case s.State&sceneStates != 0:
		return fmt.Errorf("%w: semantic state %s belongs to the scene", ErrInvalid, s.State&sceneStates)
	case s.Availability > ContentRetired:
		return fmt.Errorf("%w: content availability %d", ErrInvalid, s.Availability)
	}
	for _, relation := range s.Relations {
		if relation.Kind > Controls {
			return fmt.Errorf("%w: relation kind %d", ErrInvalid, relation.Kind)
		}
	}
	return nil
}

// Semantic describes an element for observation.
type Semantic struct {
	Role        Role
	Name        string
	Description string
	Value       string
	State       SemanticState
	Sensitive   bool
	Relations   []Relation
	// Content is the version of what is described, for actions that name what they are about.
	Content      ContentVersion
	Availability ContentAvailability
}

// ActionDescription describes an operation and whether it can run. Disabled is separate from
// Reason, which the query budget may cut off entirely.
type ActionDescription struct {
	ID                 ActionID
	Label              string
	ParameterType      string
	ResultType         string
	Disabled           bool
	Reason             string
	RequiresParameters bool
	TruncatedText      TextTruncation
}

// TextTruncation records which fields lost text to the query budget.
type TextTruncation uint8

const (
	NameTruncated TextTruncation = 1 << iota
	DescriptionTruncated
	ValueTruncated
	LabelTruncated
	ReasonTruncated
)

type SemanticNode struct {
	Target Target
	Parent Target
	Key    string
	Semantic
	Bounds        image.Rectangle
	HasBounds     bool
	Actions       []ActionDescription
	TruncatedText TextTruncation
}
