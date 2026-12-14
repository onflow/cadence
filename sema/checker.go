/*
 * Cadence - The resource-oriented smart contract programming language
 *
 * Copyright Flow Foundation
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package sema

import (
	goErrors "errors"
	"math"
	"math/big"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/onflow/cadence/ast"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/common/persistent"
	"github.com/onflow/cadence/errors"
	"github.com/onflow/cadence/fixedpoint"
)

const ArgumentLabelNotRequired = "_"
const SelfIdentifier = "self"
const BaseIdentifier = "base"
const BeforeIdentifier = "before"
const ResultIdentifier = "result"

var beforeType = func() *FunctionType {

	typeParameter := &TypeParameter{
		Name:      "T",
		TypeBound: AnyStructType,
	}

	typeAnnotation := NewTypeAnnotation(
		&GenericType{
			TypeParameter: typeParameter,
		},
	)

	return &FunctionType{
		Purity: FunctionPurityView,
		TypeParameters: []*TypeParameter{
			typeParameter,
		},
		Parameters: []Parameter{
			{
				Label:          ArgumentLabelNotRequired,
				Identifier:     "value",
				TypeAnnotation: typeAnnotation,
			},
		},
		ReturnTypeAnnotation: typeAnnotation,
	}
}()

type ValidTopLevelDeclarationsHandlerFunc func(common.Location) common.DeclarationKindSet

type ActivationHandlerFunc func(common.Location) *VariableActivation

type CheckHandlerFunc func(checker *Checker, check func())

type ResolvedLocation struct {
	Location    common.Location
	Identifiers []ast.Identifier
}

type LocationHandlerFunc func(identifiers []ast.Identifier, location common.Location) ([]ResolvedLocation, error)

type ImportHandlerFunc func(checker *Checker, importedLocation common.Location, importRange ast.Range) (Import, error)

type MemberAccountAccessHandlerFunc func(checker *Checker, memberLocation common.Location) bool

type PurityCheckScope struct {
	// whether encountering an impure operation should cause an error
	EnforcePurity   bool
	ActivationDepth int
}

type ContractValueHandlerFunc func(
	checker *Checker,
	declaration *ast.CompositeDeclaration,
	compositeType *CompositeType,
) ValueDeclaration

// Checker

type Checker struct {
	// memoryGauge is used for metering memory usage
	memoryGauge             common.MemoryGauge
	Location                common.Location
	expectedType            Type
	resources               *Resources
	valueActivations        *VariableActivations
	currentMemberExpression *ast.MemberExpression
	typeActivations         *VariableActivations
	containerTypes          map[Type]bool
	Program                 *ast.Program
	PositionInfo            *PositionInfo
	Config                  *Config
	Elaboration             *Elaboration
	// initialized lazily. use beforeExtractor()
	_beforeExtractor                   *BeforeExtractor
	errors                             []error
	functionActivations                *FunctionActivations
	purityCheckScopes                  []PurityCheckScope
	inCondition                        bool
	inInterface                        bool
	allowSelfResourceFieldInvalidation bool
	inInvocation                       bool
	inCreate                           bool
	isChecked                          bool
	inAssignment                       bool
	importedProgramHadErrors           bool
	parent                             ast.Element
}

var _ ast.DeclarationVisitor[struct{}] = &Checker{}
var _ ast.StatementVisitor[struct{}] = &Checker{}
var _ ast.ExpressionVisitor[Type] = &Checker{}

var baseFunctionType = NewSimpleFunctionType(
	FunctionPurityImpure,
	nil,
	VoidTypeAnnotation,
)

func NewVariableActivationsFromHandler(
	handler ActivationHandlerFunc,
	location common.Location,
	defaultActivation *VariableActivation,
) *VariableActivations {
	var activation *VariableActivation
	if handler != nil {
		activation = handler(location)
	}
	if activation == nil {
		activation = defaultActivation
	}
	return NewVariableActivations(activation)
}

func NewChecker(
	program *ast.Program,
	location common.Location,
	memoryGauge common.MemoryGauge,
	config *Config,
) (*Checker, error) {

	if location == nil {
		return nil, errors.NewDefaultUserError("missing location")
	}

	if config.AccessCheckMode == AccessCheckModeDefault {
		return nil, errors.NewDefaultUserError("invalid default access check mode")
	}

	functionActivations := &FunctionActivations{
		// Pre-allocate a common function depth
		activations: make([]*FunctionActivation, 0, 2),
	}
	functionActivations.EnterFunction(
		baseFunctionType,
		0,
	)

	elaboration := NewElaboration(memoryGauge)

	checker := &Checker{
		Program:             program,
		Location:            location,
		Config:              config,
		Elaboration:         elaboration,
		resources:           NewResources(),
		functionActivations: functionActivations,
		containerTypes:      map[Type]bool{},
		purityCheckScopes:   []PurityCheckScope{{}},
		memoryGauge:         memoryGauge,
	}

	// Initialize value activations

	checker.valueActivations = NewVariableActivationsFromHandler(
		config.BaseValueActivationHandler,
		location,
		BaseValueActivation,
	)

	// Initialize type activations

	checker.typeActivations = NewVariableActivationsFromHandler(
		config.BaseTypeActivationHandler,
		location,
		BaseTypeActivation,
	)

	// Initialize position info, if enabled
	if checker.Config.PositionInfoEnabled {
		checker.PositionInfo = NewPositionInfo()
	}

	return checker, nil
}

func (checker *Checker) SubChecker(program *ast.Program, location common.Location) (*Checker, error) {
	return NewChecker(
		program,
		location,
		checker.memoryGauge,
		checker.Config,
	)
}

func (checker *Checker) SetMemoryGauge(gauge common.MemoryGauge) {
	checker.memoryGauge = gauge
}

func (checker *Checker) IsChecked() bool {
	return checker.isChecked
}

func (checker *Checker) CurrentPurityScope() PurityCheckScope {
	return checker.purityCheckScopes[len(checker.purityCheckScopes)-1]
}

func (checker *Checker) PushNewPurityScope(enforce bool, depth int) {
	checker.purityCheckScopes = append(
		checker.purityCheckScopes,
		PurityCheckScope{
			EnforcePurity:   enforce,
			ActivationDepth: depth,
		},
	)
}

func (checker *Checker) PopPurityScope() PurityCheckScope {
	scope := checker.CurrentPurityScope()
	checker.purityCheckScopes = checker.purityCheckScopes[:len(checker.purityCheckScopes)-1]
	return scope
}

func (checker *Checker) EnforcePurity(operation ast.Element, purity FunctionPurity) {
	if purity == FunctionPurityImpure {
		checker.ObserveImpureOperation(operation)
	}
}

func (checker *Checker) ObserveImpureOperation(operation ast.Element) {
	scope := checker.CurrentPurityScope()
	if scope.EnforcePurity {
		checker.report(
			&PurityError{
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, operation),
			},
		)
	}
}

func (checker *Checker) InNewPurityScope(enforce bool, f func()) {
	checker.PushNewPurityScope(enforce, checker.ValueActivationDepth())
	f()
	checker.PopPurityScope()
}

type stopChecking struct{}

func (checker *Checker) Check() error {
	if !checker.IsChecked() {
		checker.Elaboration.setIsChecking(true)
		checker.errors = nil
		check := func() {
			if checker.Config.ErrorShortCircuitingEnabled {
				defer func() {
					switch recovered := recover().(type) {
					case stopChecking:
						// checking should stop
						break
					case nil:
						// nothing was recovered
						break
					default:
						// re-panic what was recovered
						panic(recovered)
					}
				}()
			}

			checker.CheckProgram(checker.Program)
		}
		if checker.Config.CheckHandler != nil {
			checker.Config.CheckHandler(checker, check)
		} else {
			check()
		}

		if checker.PositionInfo != nil {
			checker.declareGlobalRanges()
		}

		checker.Elaboration.setIsChecking(false)
		checker.Elaboration.HasErrors = len(checker.errors) > 0 || checker.importedProgramHadErrors
		checker.isChecked = true

		checker.resources.Reclaim()
		checker.resources = nil
	}
	err := checker.CheckerError()
	if err != nil {
		return err
	}
	return nil
}

func (checker *Checker) CheckerError() *CheckerError {
	if len(checker.errors) > 0 {
		return &CheckerError{
			Location: checker.Location,
			Errors:   checker.errors,
		}
	}
	return nil
}

func (checker *Checker) report(err error) {
	if err == nil {
		return
	}

	checker.errors = append(checker.errors, err)
	if checker.Config.ErrorShortCircuitingEnabled {
		panic(stopChecking{})
	}
}

func (checker *Checker) CheckProgram(program *ast.Program) {

	// Declare imports
	allImported := map[Imported]struct{}{}
	for _, declaration := range program.ImportDeclarations() {
		checker.declareImportDeclaration(declaration, allImported)
	}

	// Declare interface and composite types

	registerInElaboration := func(ty Type) {
		switch typedType := ty.(type) {
		case *InterfaceType:
			checker.Elaboration.SetInterfaceType(typedType.ID(), typedType)
		case *CompositeType:
			checker.Elaboration.SetCompositeType(typedType.ID(), typedType)
		case *EntitlementType:
			checker.Elaboration.SetEntitlementType(typedType.ID(), typedType)
		case *EntitlementMapType:
			checker.Elaboration.SetEntitlementMapType(typedType.ID(), typedType)
		default:
			panic(errors.NewUnreachableError())
		}
	}

	for _, declaration := range program.EntitlementDeclarations() {
		entitlementType := checker.declareEntitlementType(declaration)

		// NOTE: register types in elaboration
		// *after* the full container chain is fully set up

		VisitThisAndNested(entitlementType, registerInElaboration)
	}

	for _, declaration := range program.EntitlementMappingDeclarations() {
		entitlementType := checker.declareEntitlementMappingType(declaration)

		// NOTE: register types in elaboration
		// *after* the full container chain is fully set up

		VisitThisAndNested(entitlementType, registerInElaboration)
	}

	// NOTE: Resolving interface conformances and registering types in elaboration
	// must be done *after* the full container chain is fully set up for *all* interfaces types.
	// This is because initializing the explicit interface conformances (`explicitInterfaceConformances()`)
	// requires the other interfaces to be already defined.
	// Therefore, this is done in two steps.

	for _, declaration := range program.InterfaceDeclarations() {
		interfaceType := checker.declareInterfaceType(declaration)
		VisitThisAndNested(interfaceType, registerInElaboration)
	}

	for _, declaration := range program.CompositeDeclarations() {
		compositeType := checker.declareCompositeType(declaration)

		// NOTE: register types in elaboration
		// *after* the full container chain is fully set up

		VisitThisAndNested(compositeType, registerInElaboration)
	}

	// Resolve conformances
	for _, declaration := range program.InterfaceDeclarations() {
		interfaceType := checker.Elaboration.InterfaceDeclarationType(declaration)
		interfaceType.ExplicitInterfaceConformances =
			checker.explicitInterfaceConformances(declaration, interfaceType)
	}

	for _, declaration := range program.AttachmentDeclarations() {
		compositeType := checker.declareAttachmentType(declaration)

		// NOTE: register types in elaboration
		// *after* the full container chain is fully set up

		VisitThisAndNested(compositeType, registerInElaboration)
	}

	// Declare interfaces' and composites' members

	for _, declaration := range program.InterfaceDeclarations() {
		checker.declareInterfaceMembersAndValue(declaration)
	}

	for _, declaration := range program.CompositeDeclarations() {
		checker.declareCompositeLikeMembersAndValue(declaration)
	}

	for _, declaration := range program.AttachmentDeclarations() {
		checker.declareAttachmentMembersAndValue(declaration)
	}

	// Declare events, functions, and transactions

	for _, declaration := range program.FunctionDeclarations() {
		checker.declareGlobalFunctionDeclaration(declaration)
	}

	for _, declaration := range program.TransactionDeclarations() {
		checker.declareTransactionDeclaration(declaration)
	}

	// Resolve the inclusions of entitlement mappings before checking any declaration that may use them

	checker.resolveEntitlementMappingsInclusions(program.EntitlementMappingDeclarations())

	// Check all declarations

	declarations := program.Declarations()

	checker.checkTopLevelDeclarationsValidity(declarations)

	for _, declaration := range declarations {

		// Skip import declarations, they are already handled above
		if _, isImport := declaration.(*ast.ImportDeclaration); isImport {
			continue
		}

		ast.AcceptDeclaration[struct{}](declaration, checker)
		checker.declareGlobalDeclaration(declaration)
	}
}

func (checker *Checker) checkTopLevelDeclarationsValidity(declarations []ast.Declaration) {
	validTopLevelDeclarationsHandler := checker.Config.ValidTopLevelDeclarationsHandler

	if validTopLevelDeclarationsHandler == nil {
		return
	}

	validTopLevelDeclarations := validTopLevelDeclarationsHandler(checker.Location)

	for _, declaration := range declarations {
		checker.checkTopLevelDeclarationValidity(declaration, validTopLevelDeclarations)
	}
}

func (checker *Checker) checkTopLevelDeclarationValidity(
	declaration ast.Declaration,
	validTopLevelDeclarations common.DeclarationKindSet,
) {
	declarationKind := declaration.DeclarationKind()

	if validTopLevelDeclarations.Has(declarationKind) {
		return
	}

	var errorRange ast.Range

	identifier := declaration.DeclarationIdentifier()
	if identifier == nil {
		position := declaration.StartPosition()
		errorRange = ast.NewRange(
			checker.memoryGauge,
			position,
			position,
		)
	} else {
		errorRange = ast.NewRangeFromPositioned(checker.memoryGauge, identifier)
	}

	checker.report(
		&InvalidTopLevelDeclarationError{
			DeclarationKind: declarationKind,
			Range:           errorRange,
		},
	)
}

func (checker *Checker) declareGlobalFunctionDeclaration(declaration *ast.FunctionDeclaration) {
	functionType := checker.functionType(
		declaration.IsNative(),
		declaration.Purity,
		declaration.TypeParameterList,
		declaration.ParameterList,
		declaration.ReturnTypeAnnotation,
	)
	checker.Elaboration.SetFunctionDeclarationFunctionType(declaration, functionType)
	checker.declareFunctionDeclaration(declaration, functionType)
}

func (checker *Checker) checkTransfer(transfer *ast.Transfer, valueType Type) {
	if valueType.IsResourceType() {
		if !transfer.Operation.IsMove() {
			checker.report(
				&IncorrectTransferOperationError{
					ActualOperation:   transfer.Operation,
					ExpectedOperation: ast.TransferOperationMove,
					Range:             ast.NewRangeFromPositioned(checker.memoryGauge, transfer),
				},
			)
		}
	} else if !valueType.IsInvalidType() {
		if transfer.Operation.IsMove() {
			checker.report(
				&IncorrectTransferOperationError{
					ActualOperation:   transfer.Operation,
					ExpectedOperation: ast.TransferOperationCopy,
					Range:             ast.NewRangeFromPositioned(checker.memoryGauge, transfer),
				},
			)
		}
	}
}

// This method is only used for checking invocation-expression.
// This is also temporary, until the type inferring support is added for func arguments
// TODO: Remove this method
func (checker *Checker) checkTypeCompatibility(expression ast.Expression, valueType Type, targetType Type) bool {
	switch typedExpression := expression.(type) {
	case *ast.IntegerExpression:
		unwrappedTargetType := UnwrapOptionalType(targetType)

		if IsSameTypeKind(unwrappedTargetType, IntegerType) {
			CheckIntegerLiteral(checker.memoryGauge, typedExpression, unwrappedTargetType, checker.report)

			return true

		} else if IsSameTypeKind(unwrappedTargetType, TheAddressType) {
			CheckAddressLiteral(checker.memoryGauge, typedExpression, checker.report)

			return true
		}

	case *ast.FixedPointExpression:
		unwrappedTargetType := UnwrapOptionalType(targetType)

		if IsSameTypeKind(unwrappedTargetType, FixedPointType) {
			valueTypeOK := CheckFixedPointLiteral(checker.memoryGauge, typedExpression, valueType, checker.report)
			if valueTypeOK {
				CheckFixedPointLiteral(checker.memoryGauge, typedExpression, unwrappedTargetType, checker.report)
			}
			return true
		}

	case *ast.ArrayExpression:

		// Variable sized array literals are compatible with constant sized target types
		// if their element type matches and the element count matches

		if variableSizedValueType, isVariableSizedValue :=
			valueType.(*VariableSizedType); isVariableSizedValue {

			if constantSizedTargetType, isConstantSizedTarget :=
				targetType.(*ConstantSizedType); isConstantSizedTarget {

				valueElementType := variableSizedValueType.ElementType(false)
				targetElementType := constantSizedTargetType.ElementType(false)

				literalCount := int64(len(typedExpression.Values))

				if IsSubType(valueElementType, targetElementType) {

					expectedSize := constantSizedTargetType.Size

					if literalCount == expectedSize {
						return true
					}

					checker.report(
						&ConstantSizedArrayLiteralSizeError{
							ExpectedSize: expectedSize,
							ActualSize:   literalCount,
							Range:        typedExpression.Range,
						},
					)
				}
			}
		}

	case *ast.StringExpression:
		unwrappedTargetType := UnwrapOptionalType(targetType)

		if IsSameTypeKind(unwrappedTargetType, CharacterType) {
			checker.checkCharacterLiteral(typedExpression)

			return true
		}
	}

	return IsSubType(valueType, targetType)
}

// CheckIntegerLiteral checks that the value of the integer literal
// fits into range of the target integer type
func CheckIntegerLiteral(memoryGauge common.MemoryGauge, expression *ast.IntegerExpression, targetType Type, report func(error)) bool {
	ranged, ok := targetType.(IntegerRangedType)

	// if this isn't an integer ranged type, report a mismatch
	if !ok {
		report(&TypeMismatchWithDescriptionError{
			ActualType:              targetType,
			ExpectedTypeDescription: "an integer type",
			Range:                   ast.NewRangeFromPositioned(memoryGauge, expression),
		})
	}
	minInt := ranged.MinInt()
	maxInt := ranged.MaxInt()

	if !checkIntegerRange(expression.Value, minInt, maxInt) {
		if report != nil {
			report(&InvalidIntegerLiteralRangeError{
				ExpectedType:   targetType,
				ExpectedMinInt: minInt,
				ExpectedMaxInt: maxInt,
				Range:          ast.NewRangeFromPositioned(memoryGauge, expression),
			})
		}

		return false
	}

	return true
}

// CheckFixedPointLiteral checks that the value of the fixed-point literal
// fits into range of the target fixed-point type
func CheckFixedPointLiteral(
	memoryGauge common.MemoryGauge,
	expression *ast.FixedPointExpression,
	targetType Type,
	report func(error),
) bool {

	// The target type might just be an integer type,
	// in which case only the integer range can be checked.

	switch targetType := targetType.(type) {
	case FractionalRangedType:
		minInt := targetType.MinInt()
		maxInt := targetType.MaxInt()
		scale := targetType.Scale()
		minFractional := targetType.MinFractional()
		maxFractional := targetType.MaxFractional()

		if expression.Scale > scale {
			if report != nil {
				report(&InvalidFixedPointLiteralScaleError{
					ExpectedType:  targetType,
					ExpectedScale: scale,
					Range:         ast.NewRangeFromPositioned(memoryGauge, expression),
				})
			}

			return false
		}

		if !fixedpoint.CheckRange(
			expression.Negative,
			expression.UnsignedInteger,
			expression.Fractional,
			minInt,
			minFractional,
			maxInt,
			maxFractional,
		) {
			if report != nil {
				report(&InvalidFixedPointLiteralRangeError{
					ExpectedType:          targetType,
					ExpectedMinInt:        minInt,
					ExpectedMinFractional: minFractional,
					ExpectedMaxInt:        maxInt,
					ExpectedMaxFractional: maxFractional,
					Range:                 ast.NewRangeFromPositioned(memoryGauge, expression),
				})
			}

			return false
		}

	case IntegerRangedType:
		minInt := targetType.MinInt()
		maxInt := targetType.MaxInt()

		integerValue := new(big.Int).Set(expression.UnsignedInteger)

		if expression.Negative {
			integerValue.Neg(expression.UnsignedInteger)
		}

		if !checkIntegerRange(integerValue, minInt, maxInt) {
			if report != nil {
				report(&InvalidIntegerLiteralRangeError{
					ExpectedType:   targetType,
					ExpectedMinInt: minInt,
					ExpectedMaxInt: maxInt,
					Range:          ast.NewRangeFromPositioned(memoryGauge, expression),
				})
			}

			return false
		}
	}

	return true
}

// CheckAddressLiteral checks that the value of the integer literal
// fits into the range of an address (64 bits), and is hexadecimal
func CheckAddressLiteral(memoryGauge common.MemoryGauge, expression *ast.IntegerExpression, report func(error)) bool {
	rangeMin := AddressTypeMinIntBig
	rangeMax := AddressTypeMaxIntBig

	valid := true

	if expression.Base != 16 {
		if report != nil {
			report(&InvalidAddressLiteralError{
				Range: ast.NewRangeFromPositioned(memoryGauge, expression),
			})
		}

		valid = false
	}

	if !checkIntegerRange(expression.Value, rangeMin, rangeMax) {
		if report != nil {
			report(&InvalidAddressLiteralError{
				Range: ast.NewRangeFromPositioned(memoryGauge, expression),
			})
		}

		valid = false
	}

	return valid
}

func checkIntegerRange(value, min, max *big.Int) bool {
	return (min == nil || value.Cmp(min) >= 0) &&
		(max == nil || value.Cmp(max) <= 0)
}

func (checker *Checker) declareGlobalDeclaration(declaration ast.Declaration) {
	identifier := declaration.DeclarationIdentifier()
	if identifier == nil {
		return
	}
	name := identifier.Identifier
	checker.declareGlobalValue(name)
	checker.declareGlobalType(name)
}

func (checker *Checker) declareGlobalValue(name string) {
	variable := checker.valueActivations.Find(name)
	if variable == nil {
		return
	}
	checker.Elaboration.SetGlobalValue(name, variable)
}

func (checker *Checker) declareGlobalType(name string) {
	ty := checker.typeActivations.Find(name)
	if ty == nil {
		return
	}
	checker.Elaboration.SetGlobalType(name, ty)
}

func (checker *Checker) checkResourceMoveOperation(valueExpression ast.Expression, valueType Type) {
	// The check is only necessary for resources.
	// Bail out early if the value is not a resource

	if !valueType.IsResourceType() {
		return
	}

	// Check the moved expression is wrapped in a unary expression with the move operation (<-).
	// Report an error if not and bail out if it is missing or another unary operator is used

	unaryExpression, ok := valueExpression.(*ast.UnaryExpression)
	if !ok || unaryExpression.Operation != ast.OperationMove {
		checker.report(
			&MissingMoveOperationError{
				Pos: valueExpression.StartPosition(),
			},
		)
		return
	}
}

func (checker *Checker) inLoop() bool {
	return checker.functionActivations.Current().InLoop()
}

func (checker *Checker) findAndCheckValueVariable(identifierExpression *ast.IdentifierExpression, recordOccurrence bool) *Variable {
	identifier := identifierExpression.Identifier
	variable := checker.valueActivations.Find(identifier.Identifier)
	if variable == nil {
		checker.report(
			&NotDeclaredError{
				ExpectedKind: common.DeclarationKindVariable,
				Name:         identifier.Identifier,
				Expression:   identifierExpression,
				Pos:          identifier.StartPosition(),
			},
		)
		return nil
	}

	if checker.PositionInfo != nil && recordOccurrence && identifier.Identifier != "" {
		checker.recordVariableReferenceOccurrence(
			identifier.StartPosition(),
			identifier.EndPosition(checker.memoryGauge),
			variable,
		)
	}

	return variable
}

// ConvertType converts an AST type representation to a sema type
func (checker *Checker) ConvertType(t ast.Type) Type {
	switch t := t.(type) {
	case *ast.NominalType:
		return checker.convertNominalType(t)

	case *ast.VariableSizedType:
		return checker.convertVariableSizedType(t)

	case *ast.ConstantSizedType:
		return checker.convertConstantSizedType(t)

	case *ast.FunctionType:
		return checker.convertFunctionType(t)

	case *ast.OptionalType:
		return checker.convertOptionalType(t)

	case *ast.DictionaryType:
		return checker.convertDictionaryType(t)

	case *ast.ReferenceType:
		return checker.convertReferenceType(t)

	case *ast.IntersectionType:
		return checker.convertIntersectionType(t)

	case *ast.InstantiationType:
		return checker.convertInstantiationType(t)

	case nil:
		checker.report(&MissingTypeError{
			Range: ast.NewRangeFromPositioned(checker.memoryGauge, t),
		})
		return InvalidType

	default:
		checker.report(&UnconvertibleTypeError{
			Range: ast.NewRangeFromPositioned(checker.memoryGauge, t),
		})
		return InvalidType
	}
}

func CheckIntersectionType(
	memoryGauge common.MemoryGauge,
	types []*InterfaceType,
	report func(func(*ast.IntersectionType) error),
) Type {
	intersectionRanges := make(map[*InterfaceType]func(*ast.IntersectionType) ast.Range, len(types))
	intersectionsCompositeKind := common.CompositeKindUnknown
	memberSet := map[string]*InterfaceType{}

	for i, interfaceType := range types {
		interfaceCompositeKind := interfaceType.CompositeKind

		if intersectionsCompositeKind == common.CompositeKindUnknown {
			intersectionsCompositeKind = interfaceCompositeKind

		} else if interfaceCompositeKind != intersectionsCompositeKind {
			report(func(t *ast.IntersectionType) error {
				return &IntersectionCompositeKindMismatchError{
					CompositeKind:         interfaceCompositeKind,
					PreviousCompositeKind: intersectionsCompositeKind,
					Range:                 ast.NewRangeFromPositioned(memoryGauge, t.Types[i]),
				}
			})
		}

		// The intersection must not be duplicated

		if _, exists := intersectionRanges[interfaceType]; exists {
			report(func(t *ast.IntersectionType) error {
				return &InvalidIntersectionTypeDuplicateError{
					Type:  interfaceType,
					Range: ast.NewRangeFromPositioned(memoryGauge, t.Types[i]),
				}
			})

		} else {
			intersectionRanges[interfaceType] =
				func(t *ast.IntersectionType) ast.Range {
					return ast.NewRangeFromPositioned(memoryGauge, t.Types[i])
				}
		}

		// The intersections may not have clashing members

		checkClashingMember := func(interfaceType *InterfaceType) {
			interfaceType.Members.Foreach(func(name string, member *Member) {

				if previousDeclaringInterfaceType, ok := memberSet[name]; ok {

					// If there is an overlap in members, ensure the members have the same type

					memberType := member.TypeAnnotation.Type

					prevMemberType, ok := previousDeclaringInterfaceType.Members.Get(name)
					if !ok {
						panic(errors.NewUnreachableError())
					}

					previousMemberType := prevMemberType.TypeAnnotation.Type

					if !memberType.IsInvalidType() &&
						!previousMemberType.IsInvalidType() &&
						!memberType.Equal(previousMemberType) {

						report(func(t *ast.IntersectionType) error {
							return &IntersectionMemberClashError{
								Name:                  name,
								RedeclaringType:       interfaceType,
								OriginalDeclaringType: previousDeclaringInterfaceType,
								Range:                 ast.NewRangeFromPositioned(memoryGauge, t.Types[i]),
							}
						})
					}
				} else {
					memberSet[name] = interfaceType
				}
			})
		}

		checkClashingMember(interfaceType)

		interfaceType.EffectiveInterfaceConformanceSet().
			ForEach(checkClashingMember)
	}

	// If no intersection type is given, infer `AnyResource`/`AnyStruct`
	// based on the composite kind of the intersections.

	switch intersectionsCompositeKind {
	case common.CompositeKindUnknown:
		// If no intersection type is given, and also no intersections,
		// the type is ambiguous.

		report(func(t *ast.IntersectionType) error {
			return &AmbiguousIntersectionTypeError{
				Range: ast.NewRangeFromPositioned(memoryGauge, t),
			}
		})
		return InvalidType

	case common.CompositeKindResource,
		common.CompositeKindStructure,
		common.CompositeKindContract:
		break

	default:
		panic(errors.NewUnreachableError())
	}

	return NewIntersectionType(memoryGauge, nil, types)
}

func (checker *Checker) convertIntersectionType(t *ast.IntersectionType) Type {
	// Convert the intersected types

	var intersectedTypes []*InterfaceType

	for _, intersectedType := range t.Types {
		intersectedResult := checker.ConvertType(intersectedType)

		// The intersected type must be a resource or structure interface type

		intersectedInterfaceType, ok := intersectedResult.(*InterfaceType)
		intersectedCompositeKind := common.CompositeKindUnknown
		if ok {
			intersectedCompositeKind = intersectedInterfaceType.CompositeKind
		}
		if !ok || !intersectedCompositeKind.SupportsInterfaces() {

			if !intersectedResult.IsInvalidType() {
				checker.report(&InvalidIntersectedTypeError{
					Type:  intersectedResult,
					Range: ast.NewRangeFromPositioned(checker.memoryGauge, intersectedType),
				})
			}

			// NOTE: ignore this invalid type
			// and do not add it to the intersected result
			continue
		}

		intersectedTypes = append(intersectedTypes, intersectedInterfaceType)
	}

	intersectionType := CheckIntersectionType(
		checker.memoryGauge,
		intersectedTypes,
		func(getError func(*ast.IntersectionType) error) {
			checker.report(getError(t))
		},
	)

	return intersectionType
}

func (checker *Checker) convertReferenceType(t *ast.ReferenceType) Type {

	access := UnauthorizedAccess

	if t.Authorization != nil {
		switch auth := t.Authorization.(type) {
		case ast.EntitlementSet:
			access = checker.accessFromAstAccess(ast.EntitlementAccess{EntitlementSet: auth})

		case *ast.MappedAccess:
			access = UnauthorizedAccess

			checker.report(&InvalidMappingAuthorizationError{
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, auth),
			})

		default:
			panic(errors.NewUnexpectedError("unsupported reference type authorization: %T", auth))
		}
	}

	ty := checker.ConvertType(t.Type)

	return &ReferenceType{
		Authorization: access,
		Type:          ty,
	}
}

func (checker *Checker) convertDictionaryType(t *ast.DictionaryType) Type {
	keyType := checker.ConvertType(t.KeyType)
	valueType := checker.ConvertType(t.ValueType)

	if !IsSubType(keyType, HashableStructType) {
		checker.report(
			&InvalidDictionaryKeyTypeError{
				Type:  keyType,
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, t.KeyType),
			},
		)
	}

	return &DictionaryType{
		KeyType:   keyType,
		ValueType: valueType,
	}
}

func (checker *Checker) convertOptionalType(t *ast.OptionalType) Type {
	// optional types annotations are special cased to not be considered nested so that
	// we can have mapped-entitlement optional reference fields
	ty := checker.ConvertType(t.Type)
	return &OptionalType{
		Type: ty,
	}
}

// convertFunctionType converts the given AST function type into a sema function type.
//
// NOTE: type annotations are *NOT* checked!
func (checker *Checker) convertFunctionType(t *ast.FunctionType) Type {
	parameterTypeAnnotations := t.ParameterTypeAnnotations

	var parameters []Parameter
	parameterCount := len(parameterTypeAnnotations)
	if parameterCount > 0 {
		parameters = make([]Parameter, 0, parameterCount)

		for _, parameterTypeAnnotation := range parameterTypeAnnotations {
			convertedParameterTypeAnnotation := checker.ConvertTypeAnnotation(parameterTypeAnnotation)
			parameters = append(
				parameters,
				Parameter{
					TypeAnnotation: convertedParameterTypeAnnotation,
				},
			)
		}
	}

	returnTypeAnnotation := checker.ConvertTypeAnnotation(t.ReturnTypeAnnotation)

	purity := PurityFromAnnotation(t.PurityAnnotation)

	return NewSimpleFunctionType(
		purity,
		parameters,
		returnTypeAnnotation,
	)
}

func (checker *Checker) convertConstantSizedType(t *ast.ConstantSizedType) Type {
	elementType := checker.ConvertType(t.Type)

	size := t.Size.Value

	if !t.Size.Value.IsInt64() || t.Size.Value.Sign() < 0 {
		minSize := new(big.Int)
		maxSize := new(big.Int).SetInt64(math.MaxInt64)

		checker.report(
			&InvalidConstantSizedTypeSizeError{
				ActualSize:     t.Size.Value,
				ExpectedMinInt: minSize,
				ExpectedMaxInt: maxSize,
				Range:          ast.NewRangeFromPositioned(checker.memoryGauge, t.Size),
			},
		)

		switch {
		case t.Size.Value.Cmp(minSize) < 0:
			size = minSize

		case t.Size.Value.Cmp(maxSize) > 0:
			size = maxSize
		}
	}

	finalSize := size.Int64()

	const expectedBase = 10
	if t.Size.Base != expectedBase {
		checker.report(
			&InvalidConstantSizedTypeBaseError{
				ActualBase:   t.Size.Base,
				ExpectedBase: expectedBase,
				Range:        ast.NewRangeFromPositioned(checker.memoryGauge, t.Size),
			},
		)
	}

	return &ConstantSizedType{
		Type: elementType,
		Size: finalSize,
	}
}

func (checker *Checker) convertVariableSizedType(t *ast.VariableSizedType) Type {
	elementType := checker.ConvertType(t.Type)
	return &VariableSizedType{
		Type: elementType,
	}
}

func (checker *Checker) findAndCheckTypeVariable(identifier ast.Identifier, recordOccurrence bool) *Variable {
	variable := checker.typeActivations.Find(identifier.Identifier)
	if variable == nil {
		checker.report(
			&NotDeclaredError{
				ExpectedKind: common.DeclarationKindType,
				Name:         identifier.Identifier,
				Pos:          identifier.StartPosition(),
			},
		)

		return nil
	}

	if checker.PositionInfo != nil && recordOccurrence && identifier.Identifier != "" {
		checker.recordVariableReferenceOccurrence(
			identifier.StartPosition(),
			identifier.EndPosition(checker.memoryGauge),
			variable,
		)
	}

	return variable
}

func (checker *Checker) convertNominalType(t *ast.NominalType) Type {
	variable := checker.findAndCheckTypeVariable(t.Identifier, true)
	if variable == nil {
		return InvalidType
	}

	ty := variable.Type

	var resolvedIdentifiers []ast.Identifier

	for _, identifier := range t.NestedIdentifiers {
		if containerType, ok := ty.(ContainerType); ok && containerType.IsContainerType() {
			ty, _ = containerType.GetNestedTypes().Get(identifier.Identifier)
		} else {
			if !ty.IsInvalidType() {
				checker.report(
					&InvalidNestedTypeError{
						Type: ast.NewNominalType(
							checker.memoryGauge,
							t.Identifier,
							resolvedIdentifiers,
						),
					},
				)
			}

			return InvalidType
		}

		resolvedIdentifiers = append(resolvedIdentifiers, identifier)

		if ty == nil {
			nonExistentType := ast.NewNominalType(
				checker.memoryGauge,
				t.Identifier,
				resolvedIdentifiers,
			)
			checker.report(
				&NotDeclaredError{
					ExpectedKind: common.DeclarationKindType,
					Name:         nonExistentType.String(),
					Pos:          t.StartPosition(),
				},
			)
			return InvalidType
		}

		if checker.PositionInfo != nil && identifier.Identifier != "" {
			checker.recordNestedTypeReferenceOccurrence(identifier, ty)
		}
	}

	return ty
}

// ConvertTypeAnnotation converts an AST type annotation representation
// to a sema type annotation
//
// NOTE: type annotations are *NOT* checked!
func (checker *Checker) ConvertTypeAnnotation(typeAnnotation *ast.TypeAnnotation) TypeAnnotation {
	convertedType := checker.ConvertType(typeAnnotation.Type)
	return TypeAnnotation{
		IsResource: typeAnnotation.IsResource,
		Type:       convertedType,
	}
}

func (checker *Checker) functionType(
	isNative bool,
	purity ast.FunctionPurity,
	typeParameterList *ast.TypeParameterList,
	parameterList *ast.ParameterList,
	returnTypeAnnotation *ast.TypeAnnotation,
) *FunctionType {

	// Convert type parameters (if any)

	var convertedTypeParameters []*TypeParameter
	if typeParameterList != nil {

		// Only native functions may have type parameters at the moment
		if !isNative && !typeParameterList.IsEmpty() {
			checker.report(&InvalidTypeParameterizedNonNativeFunctionError{
				Range: ast.NewRangeFromPositioned(
					checker.memoryGauge,
					typeParameterList,
				),
			})
		}

		checker.typeActivations.Enter()
		defer checker.typeActivations.Leave(func(gauge common.MemoryGauge) ast.Position {
			if returnTypeAnnotation != nil {
				return returnTypeAnnotation.EndPosition(gauge)
			} else {
				return parameterList.EndPos
			}
		})

		// All type parameters are converted at once,
		// so type bounds may currently not refer to previous type parameters

		convertedTypeParameters = checker.typeParameters(typeParameterList)

		for typeParameterIndex, typeParameter := range typeParameterList.TypeParameters {
			convertedTypeParameter := convertedTypeParameters[typeParameterIndex]

			genericType := &GenericType{
				TypeParameter: convertedTypeParameter,
			}

			_, err := checker.typeActivations.declareType(typeDeclaration{
				identifier:               typeParameter.Identifier,
				ty:                       genericType,
				declarationKind:          common.DeclarationKindTypeParameter,
				allowOuterScopeShadowing: false,
			})
			checker.report(err)

		}
	}

	// Convert parameters

	convertedParameters := checker.parameters(parameterList)

	// Convert return type

	convertedReturnTypeAnnotation := VoidTypeAnnotation
	if returnTypeAnnotation != nil {
		convertedReturnTypeAnnotation =
			checker.ConvertTypeAnnotation(returnTypeAnnotation)
	}

	return &FunctionType{
		Purity:               PurityFromAnnotation(purity),
		TypeParameters:       convertedTypeParameters,
		Parameters:           convertedParameters,
		ReturnTypeAnnotation: convertedReturnTypeAnnotation,
	}
}

func (checker *Checker) typeParameters(typeParameterList *ast.TypeParameterList) []*TypeParameter {

	var typeParameters []*TypeParameter

	typeParameterCount := len(typeParameterList.TypeParameters)
	if typeParameterCount > 0 {
		typeParameters = make([]*TypeParameter, typeParameterCount)

		for i, typeParameter := range typeParameterList.TypeParameters {

			typeBoundAnnotation := typeParameter.TypeBound
			var convertedTypeBound Type
			if typeBoundAnnotation != nil {
				convertedTypeBoundAnnotation := checker.ConvertTypeAnnotation(typeBoundAnnotation)
				checker.checkTypeAnnotation(convertedTypeBoundAnnotation, typeBoundAnnotation)
				convertedTypeBound = convertedTypeBoundAnnotation.Type
			}

			typeParameters[i] = &TypeParameter{
				Name:      typeParameter.Identifier.Identifier,
				TypeBound: convertedTypeBound,
			}
		}
	}

	return typeParameters
}

func (checker *Checker) parameters(parameterList *ast.ParameterList) []Parameter {

	// TODO: required for initializer conformance checking at the moment, optimize/refactor
	var parameters = make([]Parameter, len(parameterList.Parameters))

	if len(parameterList.Parameters) > 0 {

		for i, parameter := range parameterList.Parameters {
			convertedParameterType := checker.ConvertType(parameter.TypeAnnotation.Type)

			// NOTE: copying resource annotation from source type annotation as-is,
			// so a potential error is properly reported

			parameters[i] = Parameter{
				Label:      parameter.Label,
				Identifier: parameter.Identifier.Identifier,
				TypeAnnotation: TypeAnnotation{
					IsResource: parameter.TypeAnnotation.IsResource,
					Type:       convertedParameterType,
				},
			}
		}
	}

	return parameters
}

func (checker *Checker) recordVariableReferenceOccurrence(startPos, endPos ast.Position, variable *Variable) {
	checker.PositionInfo.recordVariableReferenceOccurrence(
		checker.memoryGauge,
		startPos,
		endPos,
		variable,
	)
}

func (checker *Checker) recordNestedTypeReferenceOccurrence(identifier ast.Identifier, nestedType Type) {
	checker.PositionInfo.recordNestedTypeReferenceOccurrence(
		checker.memoryGauge,
		checker.Elaboration,
		identifier,
		nestedType,
	)
}

func (checker *Checker) recordVariableDeclarationOccurrence(name string, variable *Variable) {
	checker.PositionInfo.recordVariableDeclarationOccurrence(
		checker.memoryGauge,
		name,
		variable,
	)
}

func (checker *Checker) recordFieldDeclarationOrigin(
	identifier ast.Identifier,
	fieldType Type,
	docString string,
) *Origin {
	return checker.PositionInfo.recordFieldDeclarationOrigin(
		checker.memoryGauge,
		identifier,
		fieldType,
		docString,
	)
}

func (checker *Checker) recordFunctionDeclarationOrigin(
	function *ast.FunctionDeclaration,
	functionType *FunctionType,
) *Origin {
	return checker.PositionInfo.recordFunctionDeclarationOrigin(
		checker.memoryGauge,
		function,
		functionType,
	)
}

func (checker *Checker) enterValueScope() {
	checker.valueActivations.Enter()
}

func (checker *Checker) leaveValueScope(getEndPosition EndPositionGetter, checkResourceLoss bool) {
	if checkResourceLoss {
		checker.checkResourceLoss(checker.valueActivations.Depth())
	}

	checker.valueActivations.Leave(getEndPosition)
}

// TODO: prune resource variables declared in function's scope
//    from `checker.resources`, so they don't get checked anymore
//    when detecting resource use after invalidation in loops

// checkResourceLoss reports an error if there is a variable in the current scope
// that has a resource type and which was not moved or destroyed.
//
// Called from two places:
//   - explicitly by `VisitReturnStatement` at the return site, so the
//     reported leak points at the `return` and the per-branch resource
//     state is still available (see the comment there);
//   - implicitly by `leaveValueScope` whenever a block scope ends.
//
// The skip condition below resolves the interaction between those two
// sites so each leak is reported exactly once, and matches the
// historical halt-suppression behavior.
func (checker *Checker) checkResourceLoss(depth int) {

	returnInfo := checker.functionActivations.Current().ReturnInfo

	// Skip only when control flow has definitely exited via return or
	// halt — that is, `DefinitelyExited` is set, AND no path through
	// the current scope reached a `break`/`continue`.
	//
	// `DefinitelyExited` is set by every termination kind (return, halt,
	// break, continue) and AND-merged across branches, so by itself it
	// captures "every path terminated somehow". The skip narrows that
	// to "via return or halt":
	//
	//   - return: `VisitReturnStatement` already called
	//     `checkResourceLoss` at the return site. Skipping here
	//     prevents the surrounding scope-leave from re-reporting the
	//     same leak.
	//
	//   - halt (a call returning `Never`, e.g. `panic(...)`): leak
	//     reporting is intentionally suppressed — the program aborts,
	//     so the resource "leak" never materializes. (Historical
	//     behavior — see e.g. the "panic statement" test in
	//     `TestCheckResourceInvalidationOfCopy`.)
	//
	//   - break / continue: do NOT skip. They set `DefinitelyExited`
	//     (so subsequent statements are correctly unreachable) and a
	//     corresponding `MaybeJumped*` flag, but they do NOT report at
	//     their site (multi-branch double-report problem; see
	//     `VisitBreakStatement`). Resources declared in the loop/switch
	//     case body that are not destroyed before the jump are real
	//     leaks that this scope-leave must report — so when a
	//     `MaybeJumped*` is set, do not skip.
	if returnInfo.DefinitelyExited && !returnInfo.MaybeJumped() {
		return
	}

	checker.valueActivations.ForEachVariableDeclaredInAndBelow(depth, func(name string, variable *Variable) {

		if variable.Type.IsResourceType() &&
			variable.DeclarationKind != common.DeclarationKindSelf &&
			!checker.resources.Get(Resource{Variable: variable}).DefinitivelyInvalidated() {

			// NOTE: a variable may be reported as lost more than once,
			// e.g. both by the return-site check and by a scope-end check.
			// This over-reporting is intentional: each "exit" of the scope
			// performs and reports its own loss check,
			// which ensures that resource loss is detected at all exits.

			checker.report(
				&ResourceLossError{
					Range: ast.NewRange(
						checker.memoryGauge,
						*variable.Pos,
						variable.Pos.Shifted(checker.memoryGauge, len(name)-1),
					),
				},
			)
		}
	})
}

type recordedResourceInvalidation struct {
	resource     Resource
	invalidation ResourceInvalidation
}

func (checker *Checker) recordResourceInvalidation(
	expression ast.Expression,
	valueType Type,
	invalidationKind ResourceInvalidationKind,
) *recordedResourceInvalidation {

	if !(invalidationKind.IsDefinite() ||
		invalidationKind == ResourceInvalidationKindMoveTemporary) {

		panic(errors.NewUnexpectedError("invalidation should be recorded as definite or temporary"))
	}

	if !valueType.IsResourceType() {
		return nil
	}

	// Invalidations in interface functions are not allowed,
	// except for temporary moves
	if invalidationKind != ResourceInvalidationKindMoveTemporary &&
		checker.inCondition &&
		checker.inInterface {

		checker.report(&InvalidInterfaceConditionResourceInvalidationError{
			Range: ast.NewRangeFromPositioned(
				checker.memoryGauge,
				expression,
			),
		})
	}

	reportInvalidNestedMove := func() {
		checker.report(
			&InvalidNestedResourceMoveError{
				Range: ast.NewRangeFromPositioned(
					checker.memoryGauge,
					expression,
				),
			},
		)
	}

	accessedSelfMember := checker.accessedSelfMember(expression)

	// Normally a field members cannot be invalidated,
	// and this check typically prevents invalidations of this kind.
	// However, during second value transfers we would like to be able to invalidate member and index
	// expressions purely for the duration of checking the second value expression in the transfer.
	// To enable this, nested move errors are not reported when the move kind of the invalidation is `Temporary`.
	switch expression.(type) {
	case *ast.MemberExpression:

		if (accessedSelfMember == nil ||
			!checker.allowSelfResourceFieldInvalidation) &&
			invalidationKind != ResourceInvalidationKindMoveTemporary {

			reportInvalidNestedMove()
			return nil
		}

	case *ast.IndexExpression:
		if invalidationKind != ResourceInvalidationKindMoveTemporary {
			reportInvalidNestedMove()
			return nil
		}
	}

	invalidation := ResourceInvalidation{
		Kind:     invalidationKind,
		StartPos: expression.StartPosition(),
		EndPos:   expression.EndPosition(checker.memoryGauge),
	}

	if checker.allowSelfResourceFieldInvalidation && accessedSelfMember != nil {
		res := Resource{Member: accessedSelfMember}

		checker.maybeAddResourceInvalidation(res, invalidation)

		return &recordedResourceInvalidation{
			resource:     res,
			invalidation: invalidation,
		}
	}

	identifierExpression, ok := expression.(*ast.IdentifierExpression)
	if !ok {
		return nil
	}

	variable := checker.findAndCheckValueVariable(identifierExpression, false)
	if variable == nil {
		return nil
	}

	if invalidationKind != ResourceInvalidationKindMoveTemporary &&
		variable.DeclarationKind == common.DeclarationKindSelf {

		checker.report(
			&InvalidSelfInvalidationError{
				InvalidationKind: invalidationKind,
				Range: ast.NewRangeFromPositioned(
					checker.memoryGauge,
					expression,
				),
			},
		)
	}

	res := Resource{Variable: variable}

	checker.maybeAddResourceInvalidation(res, invalidation)

	return &recordedResourceInvalidation{
		resource:     res,
		invalidation: invalidation,
	}
}

func (checker *Checker) checkWithResources(
	check TypeCheckFunc,
	temporaryResources *Resources,
) Type {
	originalResources := checker.resources
	checker.resources = temporaryResources
	defer func() {
		checker.resources = originalResources
	}()

	return check()
}

func (checker *Checker) checkWithReturnInfo(
	check TypeCheckFunc,
	temporaryReturnInfo *ReturnInfo,
) Type {
	functionActivation := checker.functionActivations.Current()
	initialReturnInfo := functionActivation.ReturnInfo
	functionActivation.ReturnInfo = temporaryReturnInfo
	defer func() {
		functionActivation.ReturnInfo = initialReturnInfo
	}()

	return check()
}

func (checker *Checker) checkWithInitializedMembers(
	check TypeCheckFunc,
	temporaryInitializedMembers *persistent.OrderedSet[*Member],
) Type {
	if temporaryInitializedMembers != nil {
		functionActivation := checker.functionActivations.Current()
		initializationInfo := functionActivation.InitializationInfo
		initialInitializedMembers := initializationInfo.InitializedFieldMembers
		initializationInfo.InitializedFieldMembers = temporaryInitializedMembers
		defer func() {
			initializationInfo.InitializedFieldMembers = initialInitializedMembers
		}()
	}

	return check()
}

// checkUnusedExpressionResourceLoss checks for a resource loss caused by an expression
// which has a resource type, but will not be used after its evaluation,
// i.e. implicitly dropped at this point.
//
// For example, function invocations, array literals, or dictionary literals will cause a resource loss
// if the expression is accessed immediately: e.g.
//   - `returnResource()[0]`
//   - `[<-create R(), <-create R()][0]`
//   - in an equality binary expression: `f() != nil`
//
// Basically any expression that does not have an identifier as its "base" expression
// will cause the resource to be lost.
//
// Safe expressions are identifier expressions,
// an indexing expression into a safe expression,
// or a member access on a safe expression.
func (checker *Checker) checkUnusedExpressionResourceLoss(expressionType Type, expression ast.Expression) {
	if !expressionType.IsResourceType() {
		return
	}

	// Get the base expression of the given expression, i.e. get the accessed expression
	// as long as there is one.
	//
	// For example, in the expression `foo[0].bar`, both the wrapping member access
	// expression `bar` and the wrapping indexing expression `[0]` are removed,
	// leaving the base expression `foo`

	baseExpression := expression

	for {
		accessExpression, isAccess := baseExpression.(ast.AccessExpression)
		if !isAccess {
			break
		}
		baseExpression = accessExpression.AccessedExpression()
	}

	if _, isIdentifier := baseExpression.(*ast.IdentifierExpression); isIdentifier {
		return
	}

	checker.report(
		&ResourceLossError{
			Range: ast.NewRangeFromPositioned(checker.memoryGauge, expression),
		},
	)
}

// checkResourceFieldNesting checks if any resource fields are nested
// in non resource composites (concrete or interface)
func (checker *Checker) checkResourceFieldNesting(
	members *StringMemberOrderedMap,
	compositeKind common.CompositeKind,
	baseType Type,
	fieldPositionGetter func(name string) ast.Position,
) {
	// Resource fields are only allowed in resources and contracts

	switch compositeKind {
	case common.CompositeKindResource,
		common.CompositeKindContract:

		return
	case common.CompositeKindAttachment:
		if baseType != nil && baseType.IsResourceType() {
			return
		}
	}

	// The field is not a resource or contract.
	// Check if there are any fields that have a resource type and report them

	members.Foreach(func(name string, member *Member) {
		// NOTE: check type, not resource annotation:
		// the field could have a wrong annotation

		if !member.TypeAnnotation.Type.IsResourceType() {
			return
		}

		// Skip enums' implicit rawValue field.
		// If a resource type is used as the enum raw type,
		// it is already reported

		if compositeKind == common.CompositeKindEnum &&
			name == EnumRawValueFieldName {

			return
		}

		pos := fieldPositionGetter(name)

		checker.report(
			&InvalidResourceFieldError{
				Name:          name,
				CompositeKind: compositeKind,
				Pos:           pos,
			},
		)
	})
}

// checkPotentiallyUnevaluated runs the given type checking function
// under the assumption that the checked expression might not be evaluated.
// That means that resource invalidation and returns are not definite,
// but only potential
func (checker *Checker) checkPotentiallyUnevaluated(check TypeCheckFunc) (Type, *ReturnInfo) {
	functionActivation := checker.functionActivations.Current()

	initialReturnInfo := functionActivation.ReturnInfo
	temporaryReturnInfo := initialReturnInfo.Clone()

	var temporaryInitializedMembers *persistent.OrderedSet[*Member]
	if functionActivation.InitializationInfo != nil {
		initialInitializedMembers := functionActivation.InitializationInfo.InitializedFieldMembers
		temporaryInitializedMembers = initialInitializedMembers.Clone()
	}

	initialResources := checker.resources
	temporaryResources := initialResources.Clone()
	defer temporaryResources.Reclaim()

	result := checker.checkBranch(
		check,
		temporaryReturnInfo,
		temporaryInitializedMembers,
		temporaryResources,
	)

	functionActivation.ReturnInfo.MergePotentiallyUnevaluated(temporaryReturnInfo)

	checker.resources.MergeBranches(
		temporaryResources,
		temporaryReturnInfo,
		nil,
		nil,
	)

	return result, temporaryReturnInfo
}

func (checker *Checker) ResetErrors() {
	checker.errors = nil
}

const invalidTypeDeclarationAccessModifierExplanation = "type declarations must be public"

func (checker *Checker) checkDeclarationAccessModifier(
	access Access,
	declarationKind common.DeclarationKind,
	declarationType Type,
	containerKind *common.CompositeKind,
	startPos ast.Position,
	isConstant bool,
) {
	if checker.functionActivations.IsLocal() {
		if !access.Equal(PrimitiveAccess(ast.AccessNotSpecified)) {
			checker.report(
				&InvalidAccessModifierError{
					Access:          access,
					Explanation:     "local declarations may not have an access modifier",
					DeclarationKind: declarationKind,
					Pos:             startPos,
				},
			)
		}
		return
	}

	switch access := access.(type) {
	case PrimitiveAccess:
		checker.checkPrimitiveAccess(access, isConstant, declarationKind, startPos)
	case *EntitlementMapAccess:
		checker.checkEntitlementMapAccess(declarationType, containerKind, declarationKind, startPos)
	case EntitlementSetAccess:
		checker.checkEntitlementSetAccess(containerKind, startPos)
	}
}

func (checker *Checker) checkPrimitiveAccess(
	access PrimitiveAccess,
	isConstant bool,
	declarationKind common.DeclarationKind,
	startPos ast.Position,
) {

	isTypeDeclaration := declarationKind.IsTypeDeclaration()

	switch ast.PrimitiveAccess(access) {
	case ast.AccessSelf:
		// Type declarations must be public for now

		if isTypeDeclaration {

			checker.report(
				&InvalidAccessModifierError{
					Access:          access,
					Explanation:     invalidTypeDeclarationAccessModifierExplanation,
					DeclarationKind: declarationKind,
					Pos:             startPos,
				},
			)
		}

	case ast.AccessContract,
		ast.AccessAccount:

		// Type declarations must be public for now

		if isTypeDeclaration {
			checker.report(
				&InvalidAccessModifierError{
					Access:          access,
					Explanation:     invalidTypeDeclarationAccessModifierExplanation,
					DeclarationKind: declarationKind,
					Pos:             startPos,
				},
			)
		}

	case ast.AccessNotSpecified:

		// Type declarations cannot be effectively private for now

		if isTypeDeclaration &&
			checker.Config.AccessCheckMode == AccessCheckModeNotSpecifiedRestricted {

			checker.report(
				&MissingAccessModifierError{
					DeclarationKind: declarationKind,
					Explanation:     invalidTypeDeclarationAccessModifierExplanation,
					Pos:             startPos,
				},
			)
		}

		// In strict mode, access modifiers must be given

		if checker.Config.AccessCheckMode == AccessCheckModeStrict {
			checker.report(
				&MissingAccessModifierError{
					DeclarationKind: declarationKind,
					Pos:             startPos,
				},
			)
		}
	}
}

func (checker *Checker) checkEntitlementMapAccess(
	declarationType Type,
	containerKind *common.CompositeKind,
	declarationKind common.DeclarationKind,
	startPos ast.Position,
) {
	// Mapping access may only be used inside of structs and resources.
	if containerKind == nil ||
		(*containerKind != common.CompositeKindResource &&
			*containerKind != common.CompositeKindStructure) {

		checker.report(
			&InvalidMappingAccessError{
				Pos: startPos,
			},
		)
		return
	}

	// Mapping access may only be used on fields.
	if declarationKind != common.DeclarationKindField {
		checker.report(
			&InvalidNonFieldMappingAccessError{
				DeclarationKind: declarationKind,
				Pos:             startPos,
			},
		)
	}

	if !isValidMappingAccessMemberType(declarationType) {
		checker.report(
			&InvalidMappingAccessMemberTypeError{
				Pos: startPos,
			},
		)
	}
}

func isValidMappingAccessMemberType(ty Type) bool {

	// Forbid potential reference values, statically or dynamically,
	// to prevent reference-to-reference when the field is accessed
	// on a reference value.

	switch declarationType := ty.(type) {
	case *ReferenceType:
		return false

	case *OptionalType:
		return isValidMappingAccessMemberType(declarationType.Type)

	default:
		switch ty {
		case AnyStructType, AnyType:
			return false
		}

		return true
	}
}

func (checker *Checker) checkEntitlementSetAccess(
	containerKind *common.CompositeKind,
	startPos ast.Position,
) {
	if containerKind == nil ||
		(*containerKind != common.CompositeKindResource &&
			*containerKind != common.CompositeKindStructure &&
			*containerKind != common.CompositeKindAttachment) {
		checker.report(
			&InvalidEntitlementAccessError{
				Pos: startPos,
			},
		)
		return
	}
}

func (checker *Checker) checkFieldsAccessModifier(
	fields []*ast.FieldDeclaration,
	members *StringMemberOrderedMap,
	containerKind *common.CompositeKind,
) {
	for _, field := range fields {
		isConstant := field.VariableKind == ast.VariableKindConstant
		member, present := members.Get(field.Identifier.Identifier)
		if present {
			checker.checkDeclarationAccessModifier(
				member.Access,
				field.DeclarationKind(),
				member.TypeAnnotation.Type,
				containerKind,
				field.StartPos,
				isConstant,
			)
		}
	}
}

// checkCharacterLiteral checks that the string literal is a valid character,
// i.e. it has exactly one grapheme cluster.
func (checker *Checker) checkCharacterLiteral(expression *ast.StringExpression) {
	if IsValidCharacter(expression.Value) {
		return
	}

	checker.report(
		&InvalidCharacterLiteralError{
			Length: uniseg.GraphemeClusterCount(expression.Value),
			Range:  ast.NewRangeFromPositioned(checker.memoryGauge, expression),
		},
	)
}

func (checker *Checker) accessFromAstAccess(access ast.Access) (result Access) {

	switch access := access.(type) {
	case ast.PrimitiveAccess:
		return PrimitiveAccess(access)

	case *ast.MappedAccess:
		semaAccess, hasAccess := checker.Elaboration.GetSemanticAccess(access)
		if hasAccess {
			return semaAccess
		}
		defer func() {
			checker.Elaboration.SetSemanticAccess(access, result)
		}()

		switch nominalType := checker.convertNominalType(access.EntitlementMap).(type) {
		case *EntitlementMapType:
			result = NewEntitlementMapAccess(nominalType)
		default:
			if nominalType != InvalidType {
				checker.report(
					&InvalidEntitlementMappingTypeError{
						Type: nominalType,
						Pos:  access.EntitlementMap.Identifier.Pos,
					},
				)
			}
			result = PrimitiveAccess(ast.AccessNotSpecified)
		}
		return

	case ast.EntitlementAccess:
		semaAccess, hasAccess := checker.Elaboration.GetSemanticAccess(access)
		if hasAccess {
			return semaAccess
		}
		defer func() {
			checker.Elaboration.SetSemanticAccess(access, result)
		}()

		astEntitlements := access.EntitlementSet.Entitlements()

		semanticEntitlements := make([]*EntitlementType, 0, len(astEntitlements))

		for _, entitlement := range astEntitlements {
			nominalType := checker.convertNominalType(entitlement)
			entitlementType, ok := nominalType.(*EntitlementType)
			if !ok {
				// don't duplicate errors when the type here is invalid, as this will have triggered an error before
				if nominalType != InvalidType {
					if _, isMap := nominalType.(*EntitlementMapType); isMap {
						checker.report(
							&MappingAccessMissingKeywordError{
								Type:  nominalType,
								Range: ast.NewRangeFromPositioned(checker.memoryGauge, entitlement),
							},
						)
					} else {
						checker.report(
							&InvalidNonEntitlementAccessError{
								Type:  nominalType,
								Range: ast.NewRangeFromPositioned(checker.memoryGauge, entitlement),
							},
						)
					}
				}
				// construct a new "entitlement" type from the nominal type in the AST, but mark it as invalid for better error messages
				entitlementType = NewEntitlementType(checker.memoryGauge, checker.Location, entitlement.Identifier.Identifier)
				entitlementType.isInvalid = true
			}
			semanticEntitlements = append(semanticEntitlements, entitlementType)
		}
		if access.EntitlementSet.Separator() == ast.Conjunction {
			result = NewEntitlementSetAccess(semanticEntitlements, Conjunction)
			return
		}
		result = NewEntitlementSetAccess(semanticEntitlements, Disjunction)
		return
	}

	panic(errors.NewUnreachableError())
}

func (checker *Checker) withSelfResourceInvalidationAllowed(f func()) {
	allowSelfResourceFieldInvalidation := checker.allowSelfResourceFieldInvalidation
	checker.allowSelfResourceFieldInvalidation = true
	defer func() {
		checker.allowSelfResourceFieldInvalidation = allowSelfResourceFieldInvalidation
	}()

	f()
}

const ResourceOwnerFieldName = "owner"

var ResourceOwnerFieldType = &OptionalType{
	Type: AccountReferenceType,
}

const ResourceUUIDFieldName = "uuid"

var ResourceUUIDFieldType = UInt64Type

const ContractAccountFieldName = "account"

var ContractAccountFieldType = &ReferenceType{
	Type:          AccountType,
	Authorization: FullyEntitledAccountAccess,
}

const contractAccountFieldDocString = `
The account where the contract is deployed in
`

const resourceOwnerFieldDocString = `
The account owning the resource, i.e. the account that stores the account, or nil if the resource is not currently in storage
`

const resourceUUIDFieldDocString = `
The automatically generated, unique ID of the resource
`

func (checker *Checker) predeclaredMembers(containerType Type) []*Member {
	var predeclaredMembers []*Member

	addPredeclaredMember := func(
		identifier string,
		fieldType Type,
		declarationKind common.DeclarationKind,
		access ast.PrimitiveAccess,
		ignoreInSerialization bool,
		docString string,
	) {
		predeclaredMembers = append(predeclaredMembers, &Member{
			ContainerType:         containerType,
			Access:                PrimitiveAccess(access),
			Identifier:            ast.NewIdentifier(checker.memoryGauge, identifier, ast.EmptyPosition),
			DeclarationKind:       declarationKind,
			VariableKind:          ast.VariableKindConstant,
			TypeAnnotation:        NewTypeAnnotation(fieldType),
			Predeclared:           true,
			IgnoreInSerialization: ignoreInSerialization,
			DocString:             docString,
		})
	}

	// All types have a predeclared member `fun isInstance(_ type: Type): Bool`

	addPredeclaredMember(
		IsInstanceFunctionName,
		IsInstanceFunctionType,
		common.DeclarationKindFunction,
		ast.AccessAll,
		true,
		isInstanceFunctionDocString,
	)

	// All types have a predeclared member `fun getType(): Type`

	addPredeclaredMember(
		GetTypeFunctionName,
		GetTypeFunctionType,
		common.DeclarationKindFunction,
		ast.AccessAll,
		true,
		getTypeFunctionDocString,
	)

	if compositeKindedType, ok := containerType.(CompositeKindedType); ok {

		switch compositeKindedType.GetCompositeKind() {
		case common.CompositeKindContract:

			// All contracts have a predeclared member
			// `access(self) let account: auth(Storage, Contracts, Keys, Inbox, Capabilities) &Account`,
			// which is ignored in serialization

			addPredeclaredMember(
				ContractAccountFieldName,
				ContractAccountFieldType,
				common.DeclarationKindField,
				ast.AccessSelf,
				true,
				contractAccountFieldDocString,
			)

		case common.CompositeKindResource:

			// All resources have two predeclared fields:

			// `access(all) let owner: &Account?`,
			// ignored in serialization

			addPredeclaredMember(
				ResourceOwnerFieldName,
				ResourceOwnerFieldType,
				common.DeclarationKindField,
				ast.AccessAll,
				true,
				resourceOwnerFieldDocString,
			)

			// `access(all) let uuid: UInt64`,
			// included in serialization

			addPredeclaredMember(
				ResourceUUIDFieldName,
				ResourceUUIDFieldType,
				common.DeclarationKindField,
				ast.AccessAll,
				false,
				resourceUUIDFieldDocString,
			)
		}

		if compositeKindedType.GetCompositeKind().SupportsAttachments() {
			addPredeclaredMember(
				CompositeForEachAttachmentFunctionName,
				CompositeForEachAttachmentFunctionType(compositeKindedType.GetCompositeKind()),
				common.DeclarationKindFunction,
				ast.AccessAll,
				true,
				compositeForEachAttachmentFunctionDocString,
			)
		}
	}

	return predeclaredMembers
}

func (checker *Checker) checkTypeAnnotation(typeAnnotation TypeAnnotation, pos ast.HasPosition) {

	switch typeAnnotation.TypeAnnotationState() {
	case TypeAnnotationStateMissingResourceAnnotation:
		checker.report(
			&MissingResourceAnnotationError{
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, pos),
			},
		)

	case TypeAnnotationStateInvalidResourceAnnotation:
		checker.report(
			&InvalidResourceAnnotationError{
				Type:  typeAnnotation.Type,
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, pos),
			},
		)

	case TypeAnnotationStateDirectEntitlementTypeAnnotation:
		checker.report(
			&DirectEntitlementAnnotationError{
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, pos),
			},
		)

	case TypeAnnotationStateDirectAttachmentTypeAnnotation:
		checker.report(
			&InvalidAttachmentAnnotationError{

				Range: ast.NewRangeFromPositioned(checker.memoryGauge, pos),
			},
		)
	}

	checker.checkInvalidInterfaceAsType(typeAnnotation.Type, pos)
	checker.checkInvalidReferenceToOptionalType(typeAnnotation.Type, pos)
	typeAnnotation.Type.CheckInstantiated(
		pos,
		checker.memoryGauge,
		checker.report,
		SeenTypes{},
	)
}

func (checker *Checker) checkInvalidInterfaceAsType(ty Type, pos ast.HasPosition) {
	rewrittenType, rewritten := RewriteWithIntersectionTypes(ty)
	if rewritten {
		checker.report(
			&InvalidInterfaceTypeError{
				ActualType:   ty,
				ExpectedType: rewrittenType,
				Range: ast.NewRange(
					checker.memoryGauge,
					pos.StartPosition(),
					pos.EndPosition(checker.memoryGauge),
				),
			},
		)
	}
}

func (checker *Checker) checkInvalidReferenceToOptionalType(ty Type, pos ast.HasPosition) {
	rewrittenType, rewritten := RewriteWithOptionalReferenceTypes(ty)
	if rewritten {
		checker.report(
			&InvalidReferenceToOptionalTypeError{
				ActualType:   ty,
				ExpectedType: rewrittenType,
				Range: ast.NewRange(
					checker.memoryGauge,
					pos.StartPosition(),
					pos.EndPosition(checker.memoryGauge),
				),
			},
		)
	}
}

func (checker *Checker) ValueActivationDepth() int {
	return checker.valueActivations.Depth()
}

func (checker *Checker) TypeActivationDepth() int {
	return checker.typeActivations.Depth()
}

func (checker *Checker) effectiveMemberAccess(access Access, containerKind ContainerKind) Access {
	switch containerKind {
	case ContainerKindComposite:
		return checker.EffectiveCompositeMemberAccess(access)
	case ContainerKindInterface:
		return checker.effectiveInterfaceMemberAccess(access)
	default:
		panic(errors.NewUnreachableError())
	}
}

func (checker *Checker) effectiveInterfaceMemberAccess(access Access) Access {
	if access.Equal(PrimitiveAccess(ast.AccessNotSpecified)) {
		return PrimitiveAccess(ast.AccessAll)
	} else {
		return access
	}
}

func (checker *Checker) EffectiveCompositeMemberAccess(access Access) Access {
	if !access.Equal(PrimitiveAccess(ast.AccessNotSpecified)) {
		return access
	}

	switch checker.Config.AccessCheckMode {
	case AccessCheckModeStrict, AccessCheckModeNotSpecifiedRestricted:
		return PrimitiveAccess(ast.AccessSelf)

	case AccessCheckModeNotSpecifiedUnrestricted, AccessCheckModeNone:
		return PrimitiveAccess(ast.AccessAll)

	default:
		panic(errors.NewUnreachableError())
	}
}

func (checker *Checker) convertInstantiationType(t *ast.InstantiationType) Type {

	ty := checker.ConvertType(t.Type)

	// Always convert (check) the type arguments,
	// even if the instantiated type is invalid

	var typeArgumentAnnotations []TypeAnnotation
	typeArgumentCount := len(t.TypeArguments)
	if typeArgumentCount > 0 {
		typeArgumentAnnotations = make([]TypeAnnotation, typeArgumentCount)

		for i, rawTypeArgument := range t.TypeArguments {
			typeArgument := checker.ConvertTypeAnnotation(rawTypeArgument)
			checker.checkTypeAnnotation(typeArgument, rawTypeArgument)
			typeArgumentAnnotations[i] = typeArgument
		}
	}

	parameterizedType, ok := ty.(ParameterizedType)
	if !ok {

		// The type is not parameterized,
		// report an error for all type arguments

		checker.report(
			&UnparameterizedTypeInstantiationError{
				Range: ast.NewRange(
					checker.memoryGauge,
					t.TypeArgumentsStartPos,
					t.EndPosition(checker.memoryGauge),
				),
			},
		)

		// Just return the converted instantiated type as-is

		return ty
	}

	typeParameters := parameterizedType.TypeParameters()
	typeParameterCount := len(typeParameters)

	typeArgumentAnnotationCount := len(typeArgumentAnnotations)
	var typeArguments []Type
	if typeArgumentAnnotationCount > 0 {
		typeArguments = make([]Type, typeArgumentAnnotationCount)

		for i, typeAnnotation := range typeArgumentAnnotations {
			typeArgument := typeAnnotation.Type
			typeArguments[i] = typeArgument

			// If the type parameter corresponding to the type argument (if any) has a type bound,
			// then check that the argument is a subtype of the type bound.

			if i < typeParameterCount {
				typeParameter := typeParameters[i]
				rawTypeArgument := t.TypeArguments[i]

				err := typeParameter.checkTypeBound(
					typeArgument,
					checker.memoryGauge,
					rawTypeArgument,
				)
				checker.report(err)
			}
		}
	}

	if typeArgumentCount != typeParameterCount {

		// The instantiation has an incorrect number of type arguments

		checker.report(
			&InvalidTypeArgumentCountError{
				TypeParameterCount: typeParameterCount,
				TypeArgumentCount:  typeArgumentCount,
				Range: ast.NewRange(
					checker.memoryGauge,
					t.TypeArgumentsStartPos,
					t.EndPos,
				),
			},
		)

		// Just return the converted instantiated type as-is

		return ty
	}

	return parameterizedType.Instantiate(
		checker.memoryGauge,
		typeArguments,
		t.TypeArguments,
		checker.report,
	)
}

func (checker *Checker) VisitExpression(expr ast.Expression, parent ast.Element, expectedType Type) Type {
	// Always return 'visibleType' as the type of the expression,
	// to avoid bubbling up type-errors of inner expressions.
	visibleType, _ := checker.visitExpression(expr, parent, expectedType)
	return visibleType
}

func (checker *Checker) visitExpression(expr ast.Expression, parent ast.Element, expectedType Type) (visibleType Type, actualType Type) {
	return checker.visitExpressionWithForceType(expr, parent, expectedType, true)
}

func (checker *Checker) VisitExpressionWithForceType(expr ast.Expression, parent ast.Element, expectedType Type, forceType bool) Type {
	// Always return 'visibleType' as the type of the expression,
	// to avoid bubbling up type-errors of inner expressions.
	visibleType, _ := checker.visitExpressionWithForceType(expr, parent, expectedType, forceType)
	return visibleType
}

func (checker *Checker) VisitExpressionWithReferenceCheck(expr ast.Expression, parent ast.Element, targetType Type) Type {

	// If the target type is or contains a reference type in particular,
	// we do NOT use it as the expected type,
	// to require an explicit type annotation and not infer it.
	//
	// This is done to avoid the following situation:
	//
	// For arguments in invocations, and for values of assignments,
	// the target type is not obvious, which is potentially dangerous
	// if the invoked function or assigned field is defined in a different location,
	// and the target type potentially requires an authorization.
	//
	// For example, consider:
	//
	//   // defined elsewhere, is going to mutate the passed array
	//   fun foo(ints: auth(Mutate) &[Int]) {}
	//
	//   let ints = [1, 2, 3]
	//   // would implicitly allow mutation
	//   foo(&ints)
	//
	// A programmer should be able to look at a piece of code,
	// and reason locally about whether a type will be inferred for a value
	// based solely on how that value is used syntactically,
	// not needing to worry about the actual or expected type of the value.
	//
	// Requiring an explicit type for *all* references,
	// independent of if they require an authorization or not,
	// is simple and allows the developer to see locally, and purely syntactically,
	// that they are passing a reference and thus must annotate it.

	expectedType := targetType
	if expectedType.IsOrContainsReferenceType() {
		expectedType = nil
	}

	visibleType := checker.VisitExpression(expr, parent, expectedType)

	// If we did not pass an expected type,
	// we must manually check that the argument type and the parameter type are compatible.

	if expectedType == nil &&
		!visibleType.IsInvalidType() &&
		!IsSubType(visibleType, targetType) {

		checker.report(
			&TypeMismatchError{
				ExpectedType: targetType,
				ActualType:   visibleType,
				Expression:   expr,
				Range:        checker.expressionRange(expr),
			},
		)
	}

	return visibleType
}

// visitExpressionWithForceType
//
// Parameters:
// expr         - Expression to check
// expectedType - Contextually expected type of the expression
// forceType    - Specifies whether to use the expected type as a hard requirement (forceType = true)
//
//	or whether to use the expected type for type inferring only (forceType = false)
//
// Return types:
// visibleType - The type that others should 'see' as the type of this expression. This could be
//
//	used as the type of the expression to avoid the type errors being delegated up.
//
// actualType  - The actual type of the expression.
func (checker *Checker) visitExpressionWithForceType(
	expr ast.Expression,
	parent ast.Element,
	expectedType Type,
	forceType bool,
) (visibleType Type, actualType Type) {

	// Cache the current contextually expected type, and set the `expectedType`
	// as the new contextually expected type.
	prevExpectedType := checker.expectedType
	prevParent := checker.parent

	checker.parent = parent
	checker.expectedType = expectedType
	defer func() {
		// Restore the prev contextually expected type
		checker.expectedType = prevExpectedType
		// Restore the prev parent
		checker.parent = prevParent
	}()

	actualType = ast.AcceptExpression[Type](expr, checker)

	checker.checkErrorsForInvalidExpressionTypes(actualType, expectedType)

	if checker.Config.ExtendedElaborationEnabled {
		checker.Elaboration.SetExpressionTypes(
			expr,
			ExpressionTypes{
				ActualType:   actualType,
				ExpectedType: expectedType,
			},
		)
	}

	if forceType &&
		expectedType != nil &&
		!expectedType.IsInvalidType() &&
		actualType != InvalidType &&
		!IsSubType(actualType, expectedType) {

		checker.report(
			&TypeMismatchError{
				ExpectedType: expectedType,
				ActualType:   actualType,
				Expression:   expr,
				Range:        checker.expressionRange(expr),
			},
		)

		// If there are type mismatch errors, return the expected type as the visible-type of the expression.
		// This is done to avoid the same error getting delegated up.
		// i.e: Impact of the mismatched type would be local to that expression only.
		return expectedType, actualType
	}

	return actualType, actualType
}

func (checker *Checker) checkErrorsForInvalidExpressionTypes(actualType Type, expectedType Type) {
	// Defensive check: If an invalid type was produced,
	// then also an error should have been reported for the invalid program.
	//
	// Check for errors first, which is cheap,
	// before checking for an invalid type, which is more expensive.

	if len(checker.errors) == 0 &&
		!checker.importedProgramHadErrors &&
		(actualType.IsInvalidType() || (expectedType != nil && expectedType.IsInvalidType())) {

		panic(errors.NewUnexpectedError("invalid type produced without error"))
	}
}

func (checker *Checker) expressionRange(expression ast.Expression) ast.Range {
	if indexExpr, ok := expression.(*ast.IndexExpression); ok {
		return ast.NewRange(
			checker.memoryGauge,
			indexExpr.TargetExpression.StartPosition(),
			indexExpr.EndPosition(checker.memoryGauge),
		)
	} else {
		return ast.NewRangeFromPositioned(checker.memoryGauge, expression)
	}
}

func (checker *Checker) declareGlobalRanges() {
	memoryGauge := checker.memoryGauge

	_ = BaseTypeActivation.ForEach(func(name string, variable *Variable) error {
		checker.PositionInfo.recordGlobalRange(memoryGauge, name, variable)
		return nil
	})

	_ = BaseValueActivation.ForEach(func(name string, variable *Variable) error {
		checker.PositionInfo.recordGlobalRange(memoryGauge, name, variable)
		return nil
	})

	checker.Elaboration.ForEachGlobalType(func(name string, variable *Variable) {
		checker.PositionInfo.recordGlobalRange(memoryGauge, name, variable)
	})

	checker.Elaboration.ForEachGlobalValue(func(name string, variable *Variable) {
		checker.PositionInfo.recordGlobalRange(memoryGauge, name, variable)
	})
}

var errFoundJump = goErrors.New("jump found")

func (checker *Checker) maybeAddResourceInvalidation(resource Resource, invalidation ResourceInvalidation) {
	functionActivation := checker.functionActivations.Current()

	returnInfo := functionActivation.ReturnInfo

	// Resource invalidations are only definite
	// if the invalidation can be definitely reached.

	if returnInfo.IsUnreachable() {
		return
	}

	var onlyPotential bool
	switch {
	case resource.Member != nil:
		onlyPotential = returnInfo.MaybeReturned ||
			returnInfo.MaybeJumped()

	case resource.Variable != nil &&
		resource.Variable.DeclarationKind != common.DeclarationKindSelf:

		declarationOffset := resource.Variable.Pos.Offset
		invalidationOffset := invalidation.StartPos.Offset

		checkJumpOffsets := func(jumpOffsets *persistent.OrderedSet[int]) bool {
			err := jumpOffsets.ForEach(func(jumpOffset int) error {
				if declarationOffset < jumpOffset && jumpOffset < invalidationOffset {
					return errFoundJump
				}
				return nil
			})
			return err == errFoundJump
		}

		// Both loop-targeting and switch-targeting jumps make the
		// invalidation only potential — the jump skips the invalidation.
		// The sets only differ in lifetime (see `LoopJumpOffsets`).
		onlyPotential = checkJumpOffsets(returnInfo.LoopJumpOffsets) ||
			checkJumpOffsets(returnInfo.SwitchJumpOffsets)
	}

	if onlyPotential {
		invalidation.Kind = invalidation.Kind.AsPotential()
	}

	// Maybe record the invalidation.
	// If there had already been an invalidation before, the new invalidation is ignored.
	// However, the repeated invalidation is still reported as an error,
	// but as a use-after invalidation error.

	checker.resources.MaybeRecordInvalidation(resource, invalidation)
}

func (checker *Checker) beforeExtractor() *BeforeExtractor {
	if checker._beforeExtractor == nil {
		checker._beforeExtractor = NewBeforeExtractor(
			checker.memoryGauge,
			// TODO: improve
			strings.ReplaceAll(checker.Location.ID(), ".", "\x00"),
			checker.report,
		)
	}
	return checker._beforeExtractor
}

func wrapWithOptionalIfNotNil(typ Type) Type {
	if typ == nil {
		return nil
	}

	return &OptionalType{
		Type: typ,
	}
}

func (checker *Checker) CheckStatement(element ast.Statement) {
	ast.AcceptStatement[struct{}](element, checker)
}

func (checker *Checker) checkStaticModifier(isStatic bool, position ast.HasPosition) {
	if isStatic && !checker.Config.AllowStaticDeclarations {
		checker.report(
			&InvalidStaticModifierError{
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, position),
			},
		)
	}
}

func (checker *Checker) checkNativeModifier(isNative bool, position ast.HasPosition) {
	if isNative && !checker.Config.AllowNativeDeclarations {
		checker.report(
			&InvalidNativeModifierError{
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, position),
			},
		)
	}
}

func (checker *Checker) leastCommonSuperType(pos ast.HasPosition, types ...Type) Type {
	superType := LeastCommonSuperType(types...)

	if superType == InvalidType {
		checker.report(
			&TypeAnnotationRequiredError{
				Cause: "cannot infer type:",
				Pos:   pos.StartPosition(),
			},
		)
	}

	return superType
}
