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
	"github.com/onflow/cadence/ast"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/common/orderedmap"
	"github.com/onflow/cadence/errors"
)

type memberRelationship uint8

const (
	memberRelationshipSibling memberRelationship = iota
	memberRelationshipInherited
)

func (checker *Checker) VisitCompositeDeclaration(declaration *ast.CompositeDeclaration) (_ struct{}) {
	checker.visitCompositeLikeDeclaration(declaration)
	return
}

func (checker *Checker) checkAttachmentBaseType(attachmentType *CompositeType, astBaseType *ast.NominalType) {

	baseType := attachmentType.baseType

	if baseType == nil {
		panic(errors.NewUnreachableError())
	}

	switch ty := baseType.(type) {
	case *InterfaceType:
		if ty.CompositeKind.SupportsAttachments() {
			return
		}

	case *CompositeType:
		if ty.Location == nil {
			break
		}
		if ty.Kind.SupportsAttachments() {
			return
		}

	case *SimpleType:
		switch ty {
		case AnyResourceType, AnyStructType, InvalidType:
			return
		}
	}

	checker.report(&InvalidBaseTypeError{
		BaseType:   baseType,
		Attachment: attachmentType,
		Range:      ast.NewRangeFromPositioned(checker.memoryGauge, astBaseType),
	})
}

func (checker *Checker) checkAttachmentMemberAccess(
	attachmentType *CompositeType,
	member *Member,
	baseType Type,
	supportedBaseEntitlements *EntitlementOrderedSet,
) {
	var requestedEntitlements *EntitlementOrderedSet

	switch memberAccess := member.Access.(type) {
	case EntitlementSetAccess:
		requestedEntitlements = memberAccess.Entitlements

	// if the attachment field/function is declared with mapped access, the domain of the map must be a
	// subset of the supported entitlements on the base. This is because the attachment reference
	// will never be able to possess any entitlements other than these, so any map relations that map
	// from other entitlements will be unreachable
	case *EntitlementMapAccess:
		requestedEntitlements = memberAccess.Domain().Entitlements

	default:
		requestedEntitlements = &orderedmap.OrderedMap[*EntitlementType, struct{}]{}
	}

	requestedEntitlements.Foreach(func(entitlement *EntitlementType, _ struct{}) {
		if !supportedBaseEntitlements.Contains(entitlement) {
			checker.report(&InvalidAttachmentEntitlementError{
				Attachment:         attachmentType,
				BaseType:           baseType,
				InvalidEntitlement: entitlement,
				Pos:                member.Identifier.Pos,
			})
		}
	})
}

func (checker *Checker) checkAttachmentMembersAccess(attachmentType *CompositeType) {

	// all the access modifiers for attachment members must be valid entitlements for the base type
	var supportedBaseEntitlements *EntitlementOrderedSet
	baseType := attachmentType.GetBaseType()
	if base, ok := attachmentType.GetBaseType().(EntitlementSupportingType); ok {
		// TODO:
		access := base.SupportedEntitlements().Access()
		if access, ok := access.(EntitlementSetAccess); ok {
			supportedBaseEntitlements = access.Entitlements
		}
	}
	if supportedBaseEntitlements == nil {
		supportedBaseEntitlements = &orderedmap.OrderedMap[*EntitlementType, struct{}]{}
	}

	attachmentType.EffectiveInterfaceConformanceSet().
		ForEach(func(interfaceType *InterfaceType) {
			interfaceType.Members.Foreach(func(_ string, member *Member) {
				checker.checkAttachmentMemberAccess(
					attachmentType,
					member,
					baseType,
					supportedBaseEntitlements,
				)
			})
		})

	attachmentType.Members.Foreach(func(_ string, member *Member) {
		checker.checkAttachmentMemberAccess(
			attachmentType,
			member,
			baseType,
			supportedBaseEntitlements,
		)
	})

}

func (checker *Checker) VisitAttachmentDeclaration(declaration *ast.AttachmentDeclaration) (_ struct{}) {
	return checker.visitAttachmentDeclaration(declaration)
}

func (checker *Checker) visitAttachmentDeclaration(declaration *ast.AttachmentDeclaration) (_ struct{}) {
	checker.visitCompositeLikeDeclaration(declaration)
	attachmentType := checker.Elaboration.CompositeDeclarationType(declaration)
	checker.checkAttachmentMembersAccess(attachmentType)
	checker.checkAttachmentBaseType(
		attachmentType,
		declaration.BaseType,
	)
	return
}

// visitCompositeDeclaration checks a previously declared composite declaration.
//
// NOTE: This function assumes that the composite type was previously declared using
// `declareCompositeType` and exists in `checker.Elaboration.CompositeDeclarationTypes`,
// and that the members and nested declarations for the composite type were declared
// through `declareCompositeMembersAndValue`.
func (checker *Checker) visitCompositeLikeDeclaration(declaration ast.CompositeLikeDeclaration) {
	compositeType := checker.Elaboration.CompositeDeclarationType(declaration)
	if compositeType == nil {
		panic(errors.NewUnreachableError())
	}

	checker.containerTypes[compositeType] = true
	defer func() {
		checker.containerTypes[compositeType] = false
	}()

	checker.checkDeclarationAccessModifier(
		checker.accessFromAstAccess(declaration.DeclarationAccess()),
		declaration.DeclarationKind(),
		compositeType,
		nil,
		declaration.StartPosition(),
		true,
	)

	members := declaration.DeclarationMembers()

	// NOTE: functions are checked separately
	declarationKind := declaration.Kind()
	checker.checkFieldsAccessModifier(members.Fields(), compositeType.Members, &declarationKind)

	checker.checkNestedIdentifiers(members)

	// Activate new scopes for nested types

	checker.typeActivations.Enter()
	defer checker.typeActivations.Leave(declaration.EndPosition)

	checker.enterValueScope()
	defer checker.leaveValueScope(declaration.EndPosition, false)

	checker.declareCompositeLikeNestedTypes(declaration, true)

	checker.resolveEntitlementMappingsInclusions(members.EntitlementMaps())

	var initializationInfo *InitializationInfo
	// The initializer must initialize all members that are fields,
	// e.g. not composite functions (which are by definition constant and "initialized")

	fields := members.Fields()
	fieldMembers := orderedmap.New[MemberFieldDeclarationOrderedMap](len(fields))

	for _, field := range fields {
		fieldName := field.Identifier.Identifier
		member, ok := compositeType.Members.Get(fieldName)
		if !ok {
			continue
		}

		fieldMembers.Set(member, field)
	}

	initializationInfo = NewInitializationInfo(compositeType, fieldMembers)

	checker.checkInitializers(
		members.Initializers(),
		members.Fields(),
		compositeType,
		declaration.DeclarationDocString(),
		compositeType.ConstructorPurity,
		compositeType.ConstructorParameters,
		ContainerKindComposite,
		initializationInfo,
	)

	checker.checkUnknownSpecialFunctions(members.SpecialFunctions())

	checker.checkCompositeFunctions(
		members.Functions(),
		compositeType,
		declaration.DeclarationDocString(),
	)

	fieldPositionGetter := func(name string) ast.Position {
		return compositeType.FieldPosition(name, declaration)
	}

	checker.checkResourceFieldNesting(
		compositeType.Members,
		compositeType.Kind,
		compositeType.baseType,
		fieldPositionGetter,
	)

	// Check conformances

	inheritedMembers := make(map[string][]*Member)

	defaultFunctions := availableDefaultFunctions(compositeType)

	for _, conformance := range compositeType.EffectiveInterfaceConformances() {
		checker.checkCompositeLikeConformance(
			declaration,
			compositeType,
			conformance.InterfaceType,
			conformance.ConformanceChainRoot,
			compositeConformanceCheckOptions{
				checkMissingMembers: true,
			},
			inheritedMembers,
			defaultFunctions,
		)
	}

	if !compositeType.IsResourceType() && compositeType.DefaultDestroyEvent != nil {
		checker.report(&DefaultDestroyEventInNonResourceError{
			Kind:  declaration.DeclarationKind().Name(),
			Range: ast.NewRangeFromPositioned(checker.memoryGauge, declaration),
		})
	}

	// NOTE: visit entitlements, then interfaces, then composites
	// DON'T use `nestedDeclarations`, because of non-deterministic order

	for _, nestedEntitlement := range members.Entitlements() {
		ast.AcceptDeclaration[struct{}](nestedEntitlement, checker)
	}

	for _, nestedEntitlement := range members.EntitlementMaps() {
		ast.AcceptDeclaration[struct{}](nestedEntitlement, checker)
	}

	for _, nestedInterface := range members.Interfaces() {
		ast.AcceptDeclaration[struct{}](nestedInterface, checker)
	}

	for _, nestedComposite := range members.Composites() {
		if compositeType.DefaultDestroyEvent != nil && nestedComposite.IsResourceDestructionDefaultEvent() {
			// we enforce elsewhere that each composite can have only one default destroy event
			checker.checkDefaultDestroyEvent(compositeType.DefaultDestroyEvent, nestedComposite, compositeType, declaration)
		}
		ast.AcceptDeclaration[struct{}](nestedComposite, checker)
	}

	for _, nestedAttachments := range members.Attachments() {
		ast.AcceptDeclaration[struct{}](nestedAttachments, checker)
	}
}

func availableDefaultFunctions(compositeType *CompositeType) map[string]struct{} {
	defaultFunctions := make(map[string]struct{})

	for _, conformance := range compositeType.EffectiveInterfaceConformances() {
		conformance.InterfaceType.Members.Foreach(func(name string, interfaceMember *Member) {
			if interfaceMember.DeclarationKind != common.DeclarationKindFunction {
				return
			}

			if interfaceMember.HasImplementation {
				defaultFunctions[name] = struct{}{}
			}
		})
	}

	return defaultFunctions
}

// declareCompositeLikeNestedTypes declares the types nested in a composite,
// and the constructors for them if `declareConstructors` is true
// and `kind` is `ContainerKindComposite`.
//
// It is used when declaring the composite's members (`declareCompositeMembersAndValue`)
// and checking the composite declaration (`visitCompositeDeclaration`).
//
// It assumes the types were previously added to the elaboration in `CompositeNestedDeclarations`,
// and the type for the declaration was added to the elaboration in `CompositeDeclarationTypes`.
func (checker *Checker) declareCompositeLikeNestedTypes(
	declaration ast.CompositeLikeDeclaration,
	declareConstructors bool,
) {
	compositeType := checker.Elaboration.CompositeDeclarationType(declaration)
	nestedDeclarations := checker.Elaboration.CompositeNestedDeclarations(declaration)

	compositeType.NestedTypes.Foreach(func(name string, nestedType Type) {

		nestedDeclaration := nestedDeclarations[name]

		identifier := nestedDeclaration.DeclarationIdentifier()
		if identifier == nil {
			// It should be impossible to have a nested declaration
			// that does not have an identifier

			panic(errors.NewUnreachableError())
		}

		// NOTE: We allow the shadowing of types here, because the type was already previously
		// declared without allowing shadowing before. This avoids a duplicate error message.

		_, err := checker.typeActivations.declareType(typeDeclaration{
			identifier:               *identifier,
			ty:                       nestedType,
			declarationKind:          nestedDeclaration.DeclarationKind(),
			access:                   checker.accessFromAstAccess(nestedDeclaration.DeclarationAccess()),
			docString:                nestedDeclaration.DeclarationDocString(),
			allowOuterScopeShadowing: true,
		})
		checker.report(err)

		if declareConstructors {

			// NOTE: Re-declare the constructor function for the nested composite declaration:
			// The constructor was previously declared in `declareCompositeMembersAndValue`
			// for this nested declaration, but the value activation for it was only temporary,
			// so that the constructor wouldn't be visible outside of the containing declaration

			nestedCompositeDeclaration, isCompositeDeclaration := nestedDeclaration.(ast.CompositeLikeDeclaration)

			if isCompositeDeclaration {

				nestedCompositeType, ok := nestedType.(*CompositeType)
				if !ok {
					// we just checked that this was a composite declaration
					panic(errors.NewUnreachableError())
				}

				// Always determine composite constructor type

				nestedConstructorType, nestedConstructorArgumentLabels :=
					CompositeLikeConstructorType(checker.Elaboration, nestedCompositeDeclaration, nestedCompositeType)

				switch nestedCompositeType.Kind {
				case common.CompositeKindContract:
					// not supported

				case common.CompositeKindEnum:
					checker.declareEnumConstructor(
						nestedCompositeDeclaration.(*ast.CompositeDeclaration),
						nestedCompositeType,
					)

				default:
					checker.declareCompositeLikeConstructor(
						nestedCompositeDeclaration,
						nestedCompositeType,
						nestedConstructorType,
						nestedConstructorArgumentLabels,
					)
				}
			}
		}
	})
}

func (checker *Checker) declareNestedDeclarations(
	containerCompositeKind common.CompositeKind,
	containerDeclarationKind common.DeclarationKind,
	nestedCompositeDeclarations []*ast.CompositeDeclaration,
	nestedAttachmentDeclaration []*ast.AttachmentDeclaration,
	nestedInterfaceDeclarations []*ast.InterfaceDeclaration,
	nestedEntitlementDeclarations []*ast.EntitlementDeclaration,
	nestedEntitlementMappingDeclarations []*ast.EntitlementMappingDeclaration,
) (
	nestedDeclarations map[string]ast.Declaration,
	nestedInterfaceTypes []*InterfaceType,
	nestedCompositeTypes []*CompositeType,
	nestedEntitlementTypes []*EntitlementType,
	nestedEntitlementMapTypes []*EntitlementMapType,
) {
	nestedDeclarations = map[string]ast.Declaration{}

	// Only concrete contracts support nested composite declarations
	if containerCompositeKind != common.CompositeKindContract {

		reportInvalidNesting := func(nestedDeclarationKind common.DeclarationKind, identifier ast.Identifier) {
			checker.report(
				&InvalidNestedDeclarationError{
					NestedDeclarationKind:    nestedDeclarationKind,
					ContainerDeclarationKind: containerDeclarationKind,
					Range:                    ast.NewRangeFromPositioned(checker.memoryGauge, identifier),
				},
			)
		}

		if len(nestedCompositeDeclarations) > 0 {

			firstNestedCompositeDeclaration := nestedCompositeDeclarations[0]

			// we want to permit this nesting under 2 conditions: the container is a resource declaration,
			// and this nested declaration is a default destroy event

			if firstNestedCompositeDeclaration.IsResourceDestructionDefaultEvent() {
				if len(nestedCompositeDeclarations) > 1 {
					firstNestedCompositeDeclaration = nestedCompositeDeclarations[1]
					reportInvalidNesting(
						firstNestedCompositeDeclaration.DeclarationKind(),
						firstNestedCompositeDeclaration.Identifier,
					)
				}
			} else {
				reportInvalidNesting(
					firstNestedCompositeDeclaration.DeclarationKind(),
					firstNestedCompositeDeclaration.Identifier,
				)
			}

		} else if len(nestedInterfaceDeclarations) > 0 {

			firstNestedInterfaceDeclaration := nestedInterfaceDeclarations[0]

			reportInvalidNesting(
				firstNestedInterfaceDeclaration.DeclarationKind(),
				firstNestedInterfaceDeclaration.Identifier,
			)
		} else if len(nestedEntitlementDeclarations) > 0 {

			firstNestedEntitlementDeclaration := nestedEntitlementDeclarations[0]

			reportInvalidNesting(
				firstNestedEntitlementDeclaration.DeclarationKind(),
				firstNestedEntitlementDeclaration.Identifier,
			)
		} else if len(nestedEntitlementMappingDeclarations) > 0 {

			firstNestedEntitlementMappingDeclaration := nestedEntitlementMappingDeclarations[0]

			reportInvalidNesting(
				firstNestedEntitlementMappingDeclaration.DeclarationKind(),
				firstNestedEntitlementMappingDeclaration.Identifier,
			)
		} else if len(nestedAttachmentDeclaration) > 0 {

			firstNestedAttachmentDeclaration := nestedAttachmentDeclaration[0]

			reportInvalidNesting(
				firstNestedAttachmentDeclaration.DeclarationKind(),
				firstNestedAttachmentDeclaration.Identifier,
			)

		}

		// NOTE: don't return, so nested declarations / types are still declared
	} else {

		// Check contract's nested composite declarations and interface declarations
		// are a resource (interface) or a struct (interface)

		checkNestedDeclaration := func(
			nestedCompositeKind common.CompositeKind,
			nestedDeclarationKind common.DeclarationKind,
			identifier ast.Identifier,
		) {
			if containerDeclarationKind.IsInterfaceDeclaration() && !nestedDeclarationKind.IsInterfaceDeclaration() {
				switch nestedCompositeKind {
				case common.CompositeKindEvent:
					break

				default:
					checker.report(
						&InvalidNestedDeclarationError{
							NestedDeclarationKind:    nestedDeclarationKind,
							ContainerDeclarationKind: containerDeclarationKind,
							Range:                    ast.NewRangeFromPositioned(checker.memoryGauge, identifier),
						},
					)
				}
			} else {
				switch nestedCompositeKind {
				case common.CompositeKindResource,
					common.CompositeKindStructure,
					common.CompositeKindAttachment,
					common.CompositeKindEvent,
					common.CompositeKindEnum:
					break

				default:
					checker.report(
						&InvalidNestedDeclarationError{
							NestedDeclarationKind:    nestedDeclarationKind,
							ContainerDeclarationKind: containerDeclarationKind,
							Range:                    ast.NewRangeFromPositioned(checker.memoryGauge, identifier),
						},
					)
				}
			}
		}

		for _, nestedDeclaration := range nestedInterfaceDeclarations {
			checkNestedDeclaration(
				nestedDeclaration.CompositeKind,
				nestedDeclaration.DeclarationKind(),
				nestedDeclaration.Identifier,
			)
		}

		for _, nestedDeclaration := range nestedCompositeDeclarations {
			checkNestedDeclaration(
				nestedDeclaration.CompositeKind,
				nestedDeclaration.DeclarationKind(),
				nestedDeclaration.Identifier,
			)
		}

		for _, nestedDeclaration := range nestedAttachmentDeclaration {
			checkNestedDeclaration(
				common.CompositeKindAttachment,
				nestedDeclaration.DeclarationKind(),
				nestedDeclaration.Identifier,
			)
		}

		// NOTE: don't return, so nested declarations / types are still declared
	}

	// Declare nested entitlements

	for _, nestedDeclaration := range nestedEntitlementDeclarations {
		if _, exists := nestedDeclarations[nestedDeclaration.Identifier.Identifier]; !exists {
			nestedDeclarations[nestedDeclaration.Identifier.Identifier] = nestedDeclaration
		}

		nestedEntitlementType := checker.declareEntitlementType(nestedDeclaration)
		nestedEntitlementTypes = append(nestedEntitlementTypes, nestedEntitlementType)
	}

	// Declare nested entitlement mappings

	for _, nestedDeclaration := range nestedEntitlementMappingDeclarations {
		if _, exists := nestedDeclarations[nestedDeclaration.Identifier.Identifier]; !exists {
			nestedDeclarations[nestedDeclaration.Identifier.Identifier] = nestedDeclaration
		}

		nestedEntitlementMapType := checker.declareEntitlementMappingType(nestedDeclaration)
		nestedEntitlementMapTypes = append(nestedEntitlementMapTypes, nestedEntitlementMapType)
	}

	// Declare nested interfaces

	for _, nestedDeclaration := range nestedInterfaceDeclarations {
		identifier := nestedDeclaration.Identifier.Identifier
		if _, exists := nestedDeclarations[identifier]; !exists {
			nestedDeclarations[identifier] = nestedDeclaration
		}

		nestedInterfaceType := checker.declareInterfaceType(nestedDeclaration)
		nestedInterfaceTypes = append(nestedInterfaceTypes, nestedInterfaceType)
	}

	// Declare nested composites

	for _, nestedDeclaration := range nestedCompositeDeclarations {
		identifier := nestedDeclaration.Identifier.Identifier
		if _, exists := nestedDeclarations[identifier]; !exists {
			nestedDeclarations[identifier] = nestedDeclaration
		}

		nestedCompositeType := checker.declareCompositeType(nestedDeclaration)
		nestedCompositeTypes = append(nestedCompositeTypes, nestedCompositeType)
	}

	// Declare nested attachments

	for _, nestedDeclaration := range nestedAttachmentDeclaration {
		identifier := nestedDeclaration.Identifier.Identifier
		if _, exists := nestedDeclarations[identifier]; !exists {
			nestedDeclarations[identifier] = nestedDeclaration
		}

		nestedCompositeType := checker.declareAttachmentType(nestedDeclaration)
		nestedCompositeTypes = append(nestedCompositeTypes, nestedCompositeType)

	}

	return
}

func (checker *Checker) declareAttachmentType(declaration *ast.AttachmentDeclaration) *CompositeType {

	composite := checker.declareCompositeType(declaration)
	composite.baseType = checker.convertNominalType(declaration.BaseType)
	return composite
}

// declareCompositeType declares the type for the given composite declaration
// and records it in the elaboration. It also recursively declares all types
// for all nested declarations.
//
// NOTE: The function does *not* declare any members or nested declarations.
//
// See `declareCompositeMembersAndValue` for the declaration of the composite type members.
// See `visitCompositeDeclaration` for the checking of the composite declaration.
func (checker *Checker) declareCompositeType(declaration ast.CompositeLikeDeclaration) *CompositeType {

	identifier := *declaration.DeclarationIdentifier()

	compositeType := &CompositeType{
		Location:    checker.Location,
		Kind:        declaration.Kind(),
		Identifier:  identifier.Identifier,
		NestedTypes: &StringTypeOrderedMap{},
		Members:     &StringMemberOrderedMap{},
	}

	variable, err := checker.typeActivations.declareType(typeDeclaration{
		identifier:               identifier,
		ty:                       compositeType,
		declarationKind:          declaration.DeclarationKind(),
		access:                   checker.accessFromAstAccess(declaration.DeclarationAccess()),
		docString:                declaration.DeclarationDocString(),
		allowOuterScopeShadowing: false,
	})
	checker.report(err)

	if checker.PositionInfo != nil && variable != nil {
		checker.recordVariableDeclarationOccurrence(
			identifier.Identifier,
			variable,
		)
	}

	// Resolve conformances

	switch declaration.Kind() {
	case common.CompositeKindEnum:
		compositeType.EnumRawType = checker.enumRawType(declaration.(*ast.CompositeDeclaration))

	case common.CompositeKindAttachment:

		// Attachments may not conform to interfaces

		conformanceList := declaration.ConformanceList()
		conformanceCount := len(conformanceList)
		if conformanceCount > 0 {
			firstConformance := conformanceList[0]
			lastConformance := conformanceList[conformanceCount-1]

			checker.report(
				&InvalidAttachmentConformancesError{
					Range: ast.NewRange(
						checker.memoryGauge,
						firstConformance.StartPosition(),
						lastConformance.EndPosition(checker.memoryGauge),
					),
				},
			)
		}

	default:
		compositeType.ExplicitInterfaceConformances =
			checker.explicitInterfaceConformances(declaration, compositeType)
	}

	// Register in elaboration

	checker.Elaboration.SetCompositeDeclarationType(declaration, compositeType)
	checker.Elaboration.SetCompositeTypeDeclaration(compositeType, declaration)

	// Activate new scope for nested declarations

	checker.typeActivations.Enter()
	defer checker.typeActivations.Leave(declaration.EndPosition)

	checker.enterValueScope()
	defer checker.leaveValueScope(declaration.EndPosition, false)

	members := declaration.DeclarationMembers()

	// Check and declare nested types

	nestedDeclarations, nestedInterfaceTypes, nestedCompositeTypes, nestedEntitlementTypes, nestedEntitlementMapTypes :=
		checker.declareNestedDeclarations(
			declaration.Kind(),
			declaration.DeclarationKind(),
			members.Composites(),
			members.Attachments(),
			members.Interfaces(),
			members.Entitlements(),
			members.EntitlementMaps(),
		)

	checker.Elaboration.SetCompositeNestedDeclarations(declaration, nestedDeclarations)

	for _, nestedEntitlementType := range nestedEntitlementTypes {
		compositeType.SetNestedType(
			nestedEntitlementType.Identifier,
			nestedEntitlementType,
		)
	}

	for _, nestedEntitlementMapType := range nestedEntitlementMapTypes {
		compositeType.SetNestedType(
			nestedEntitlementMapType.Identifier,
			nestedEntitlementMapType,
		)
	}

	for _, nestedInterfaceType := range nestedInterfaceTypes {
		compositeType.SetNestedType(
			nestedInterfaceType.Identifier,
			nestedInterfaceType,
		)
	}

	for _, nestedCompositeType := range nestedCompositeTypes {
		compositeType.SetNestedType(
			nestedCompositeType.Identifier,
			nestedCompositeType,
		)
	}

	return compositeType
}

func (checker *Checker) declareAttachmentMembersAndValue(declaration *ast.AttachmentDeclaration) {
	checker.declareCompositeLikeMembersAndValue(declaration)
}

// declareCompositeLikeMembersAndValue declares the members and the value
// (e.g. constructor function for non-contract types; instance for contracts)
// for the given composite declaration, and recursively for all nested declarations.
//
// NOTE: This function assumes that the composite type was previously declared using
// `declareCompositeType` and exists in `checker.Elaboration.CompositeDeclarationTypes`.
func (checker *Checker) declareCompositeLikeMembersAndValue(
	declaration ast.CompositeLikeDeclaration,
) {
	compositeType := checker.Elaboration.CompositeDeclarationType(declaration)
	if compositeType == nil {
		panic(errors.NewUnreachableError())
	}

	compositeKind := declaration.Kind()

	members := declaration.DeclarationMembers()

	nestedComposites := members.Composites()
	nestedAttachments := members.Attachments()
	declarationMembers := orderedmap.New[StringMemberOrderedMap](len(nestedComposites) + len(nestedAttachments))

	(func() {
		// Activate new scopes for nested types

		checker.typeActivations.Enter()
		defer checker.typeActivations.Leave(declaration.EndPosition)

		checker.enterValueScope()
		defer checker.leaveValueScope(declaration.EndPosition, false)

		// Declare nested types

		checker.declareCompositeLikeNestedTypes(declaration, false)

		// Declare nested types' explicit conformances

		for _, nestedInterfaceDeclaration := range members.Interfaces() {
			// resolve conformances
			nestedInterfaceType := checker.Elaboration.InterfaceDeclarationType(nestedInterfaceDeclaration)
			nestedInterfaceType.ExplicitInterfaceConformances =
				checker.explicitInterfaceConformances(nestedInterfaceDeclaration, nestedInterfaceType)
		}

		// NOTE: determine initializer parameter types while nested types are in scope,
		// and after declaring nested types as the initializer may use nested type in parameters

		initializers := members.Initializers()
		compositeType.ConstructorParameters = checker.initializerParameters(initializers)
		compositeType.ConstructorPurity = checker.initializerPurity(compositeKind, initializers)
		compositeType.ConstructorAccess = checker.initializerAccess(declaration, initializers)

		// Declare nested declarations' members

		for _, nestedInterfaceDeclaration := range members.Interfaces() {
			checker.declareInterfaceMembersAndValue(nestedInterfaceDeclaration)
		}

		// If this composite declaration has nested composite declaration,
		// then recursively declare the members and values of them.
		//
		// For instance, a structure `S`, defined within a contract `MyContract`,
		// as shown in the example code below, is a nested composite declaration
		// which has its own members:
		// ```
		// contract MyContract {
		//   struct S {
		//     var v: Int
		//   }
		// }
		// ```
		declareNestedComposite := func(nestedCompositeDeclaration ast.CompositeLikeDeclaration) {
			checker.declareCompositeLikeMembersAndValue(nestedCompositeDeclaration)

			// Declare nested composites' values (constructor/instance) as members of the containing composite

			identifier := *nestedCompositeDeclaration.DeclarationIdentifier()

			// Find the value declaration
			nestedCompositeDeclarationVariable :=
				checker.valueActivations.Find(identifier.Identifier)

			if ast.IsResourceDestructionDefaultEvent(identifier.Identifier) {
				// Find the default event's type declaration
				compositeDecl, ok := nestedCompositeDeclaration.(*ast.CompositeDeclaration)
				if !ok {
					panic(errors.NewUnreachableError())
				}

				checker.Elaboration.SetDefaultDestroyDeclaration(declaration, compositeDecl)
				defaultEventType :=
					checker.typeActivations.Find(identifier.Identifier)
				defaultEventComposite, ok := defaultEventType.Type.(*CompositeType)
				if !ok {
					panic(errors.NewUnreachableError())
				}
				compositeType.DefaultDestroyEvent = defaultEventComposite
			}

			// Use the nested composite's constructor access for the member.
			// This ensures that if the initializer has a more restrictive access
			// than the composite declaration itself, the constructor is not accessible
			// from locations that should not be able to call the initializer.
			nestedCompositeType := checker.Elaboration.CompositeDeclarationType(nestedCompositeDeclaration)
			memberAccess := nestedCompositeType.ConstructorAccess

			declarationMembers.Set(
				nestedCompositeDeclarationVariable.Identifier,
				&Member{
					Identifier:            identifier,
					Access:                memberAccess,
					ContainerType:         compositeType,
					TypeAnnotation:        NewTypeAnnotation(nestedCompositeDeclarationVariable.Type),
					DeclarationKind:       nestedCompositeDeclarationVariable.DeclarationKind,
					VariableKind:          ast.VariableKindConstant,
					ArgumentLabels:        nestedCompositeDeclarationVariable.ArgumentLabels,
					IgnoreInSerialization: true,
					DocString:             nestedCompositeDeclaration.DeclarationDocString(),
				},
			)
		}

		for _, nestedCompositeDeclaration := range nestedComposites {
			declareNestedComposite(nestedCompositeDeclaration)
		}
		for _, nestedAttachmentDeclaration := range nestedAttachments {
			declareNestedComposite(nestedAttachmentDeclaration)
		}

		compositeType.GetNestedTypes().Foreach(func(nestedTypeIdentifier string, nestedType Type) {

			nestedCompositeType, ok := nestedType.(*CompositeType)
			if !ok {
				return
			}

			var inheritedMembers StringMemberOrderedMap

			inheritedMembers.Foreach(func(memberName string, member *Member) {
				inheritedMember := *member
				inheritedMember.ContainerType = nestedCompositeType
				nestedCompositeType.Members.Set(memberName, &inheritedMember)
			})
		})

		// Declare members
		// NOTE: *After* declaring nested composite and interface declarations

		var members *StringMemberOrderedMap
		var fields []string
		var origins map[string]*Origin

		switch compositeKind {
		case common.CompositeKindEvent:
			// Event members are derived from the initializer's parameter list
			members, fields, origins = checker.eventMembersAndOrigins(
				initializers[0],
				compositeType,
			)

		case common.CompositeKindEnum:
			// Enum members are derived from the cases
			members, fields, origins = checker.enumMembersAndOrigins(
				declaration.DeclarationMembers(),
				compositeType,
				declaration.DeclarationKind(),
			)

		default:
			members, fields, origins = checker.defaultMembersAndOrigins(
				declaration.DeclarationMembers(),
				compositeType,
				ContainerKindComposite,
				declaration.DeclarationKind(),
			)
		}

		if compositeType.Kind == common.CompositeKindContract {
			checker.checkMemberStorability(members)
		}

		compositeType.Members = members
		compositeType.Fields = fields
		if checker.PositionInfo != nil {
			checker.PositionInfo.recordMemberOrigins(compositeType, origins)
		}
	})()

	// Always determine composite constructor type

	constructorType, constructorArgumentLabels := CompositeLikeConstructorType(checker.Elaboration, declaration, compositeType)
	constructorType.Members = declarationMembers

	// If the composite is a contract,
	// declare a value – the contract is a singleton.
	//
	// If the composite is an enum,
	// declare a special constructor which accepts the raw value,
	// and declare the enum cases as members on the constructor.
	//
	// For all other kinds, declare constructor.

	// NOTE: perform declarations after the nested scope, so they are visible after the declaration

	switch compositeType.Kind {
	case common.CompositeKindContract:
		checker.declareContractValue(
			declaration.(*ast.CompositeDeclaration),
			compositeType,
			declarationMembers,
		)

	case common.CompositeKindEnum:
		checker.declareEnumConstructor(
			declaration.(*ast.CompositeDeclaration),
			compositeType,
		)

	default:
		checker.declareCompositeLikeConstructor(
			declaration,
			compositeType,
			constructorType,
			constructorArgumentLabels,
		)
	}
}

func (checker *Checker) declareCompositeLikeConstructor(
	declaration ast.CompositeLikeDeclaration,
	compositeType *CompositeType,
	constructorType *FunctionType,
	constructorArgumentLabels []string,
) {
	// Resource and event constructors are effectively always private,
	// i.e. they should be only constructable by the locations that declare them.
	//
	// Instead of enforcing this by declaring the access as private here,
	// we allow the declared access level and check the construction in the respective
	// construction expressions, i.e. create expressions for resources
	// and emit statements for events.
	//
	// This improves the user experience for the developer:
	// If the access would be enforced as private, an import of the composite
	// would fail with an "not declared" error.

	_, err := checker.valueActivations.declare(variableDeclaration{
		identifier:               declaration.DeclarationIdentifier().Identifier,
		ty:                       constructorType,
		containerType:            compositeType,
		docString:                declaration.DeclarationDocString(),
		access:                   compositeType.ConstructorAccess,
		kind:                     declaration.DeclarationKind(),
		pos:                      declaration.DeclarationIdentifier().Pos,
		isConstant:               true,
		argumentLabels:           constructorArgumentLabels,
		allowOuterScopeShadowing: false,
	})
	checker.report(err)
}

func (checker *Checker) declareContractValue(
	declaration *ast.CompositeDeclaration,
	compositeType *CompositeType,
	declarationMembers *StringMemberOrderedMap,
) {
	contractValueHandler := checker.Config.ContractValueHandler

	if contractValueHandler != nil {
		valueDeclaration := contractValueHandler(checker, declaration, compositeType)
		_, err := checker.valueActivations.DeclareValue(valueDeclaration)
		checker.report(err)
	} else {
		_, err := checker.valueActivations.declare(variableDeclaration{
			identifier: declaration.Identifier.Identifier,
			ty:         compositeType,
			docString:  declaration.DocString,
			// NOTE: contracts are always public
			access:     PrimitiveAccess(ast.AccessAll),
			kind:       common.DeclarationKindContract,
			pos:        declaration.Identifier.Pos,
			isConstant: true,
		})
		checker.report(err)
	}

	declarationMembers.Foreach(func(name string, declarationMember *Member) {
		if compositeType.Members.Contains(name) {
			return
		}
		compositeType.Members.Set(name, declarationMember)
	})
}

func (checker *Checker) declareEnumConstructor(
	declaration *ast.CompositeDeclaration,
	compositeType *CompositeType,
) {

	enumCases := declaration.Members.EnumCases()

	var constructorOrigins map[string]*Origin

	if checker.PositionInfo != nil {
		constructorOrigins = make(map[string]*Origin, len(enumCases))
	}

	enumLookupFunctionType := EnumLookupFunctionType(compositeType)

	checker.Elaboration.SetEnumLookupFunctionType(compositeType, enumLookupFunctionType)

	memberCaseTypeAnnotation := NewTypeAnnotation(compositeType)

	for _, enumCase := range enumCases {
		caseName := enumCase.Identifier.Identifier

		if enumLookupFunctionType.Members.Contains(caseName) {
			continue
		}

		enumLookupFunctionType.Members.Set(
			caseName,
			&Member{
				ContainerType: enumLookupFunctionType,
				// enum cases are always public
				Access:          PrimitiveAccess(ast.AccessAll),
				Identifier:      enumCase.Identifier,
				TypeAnnotation:  memberCaseTypeAnnotation,
				DeclarationKind: common.DeclarationKindField,
				VariableKind:    ast.VariableKindConstant,
				DocString:       enumCase.DocString,
			},
		)

		if checker.PositionInfo != nil && constructorOrigins != nil {
			constructorOrigins[caseName] =
				checker.recordFieldDeclarationOrigin(
					enumCase.Identifier,
					compositeType,
					enumCase.DocString,
				)
		}
	}

	if checker.PositionInfo != nil {
		checker.PositionInfo.recordMemberOrigins(enumLookupFunctionType, constructorOrigins)
	}

	_, err := checker.valueActivations.declare(variableDeclaration{
		identifier: declaration.Identifier.Identifier,
		ty:         enumLookupFunctionType,
		docString:  declaration.DocString,
		// NOTE: enums are always public
		access:         PrimitiveAccess(ast.AccessAll),
		kind:           common.DeclarationKindEnum,
		pos:            declaration.Identifier.Pos,
		isConstant:     true,
		argumentLabels: []string{EnumRawValueFieldName},
	})
	checker.report(err)
}

func EnumLookupFunctionType(compositeType *CompositeType) *FunctionType {
	return &FunctionType{
		Purity:        FunctionPurityView,
		IsConstructor: true,
		Parameters: []Parameter{
			{
				Identifier:     EnumRawValueFieldName,
				TypeAnnotation: NewTypeAnnotation(compositeType.EnumRawType),
			},
		},
		ReturnTypeAnnotation: NewTypeAnnotation(
			&OptionalType{
				Type: compositeType,
			},
		),
		Members:          &StringMemberOrderedMap{},
		TypeFunctionType: compositeType,
	}
}

// checkMemberStorability check that all fields have a type that is storable.
func (checker *Checker) checkMemberStorability(members *StringMemberOrderedMap) {

	storableResults := map[*Member]bool{}

	members.Foreach(func(_ string, member *Member) {

		if member.IsStorable(storableResults) {
			return
		}

		checker.report(
			&FieldTypeNotStorableError{
				Name: member.Identifier.Identifier,
				Type: member.TypeAnnotation.Type,
				Pos:  member.Identifier.Pos,
			},
		)
	})
}

func (checker *Checker) initializerPurity(
	compositeKind common.CompositeKind,
	initializers []*ast.SpecialFunctionDeclaration,
) FunctionPurity {
	if compositeKind == common.CompositeKindEvent {
		return FunctionPurityView
	}

	// TODO: support multiple overloaded initializers
	initializerCount := len(initializers)
	if initializerCount > 0 {
		firstInitializer := initializers[0]
		return PurityFromAnnotation(firstInitializer.FunctionDeclaration.Purity)
	}

	// a composite with no initializer is view because it runs no code
	return FunctionPurityView
}

func (checker *Checker) initializerAccess(
	compositeDeclaration ast.CompositeLikeDeclaration,
	initializers []*ast.SpecialFunctionDeclaration,
) Access {
	// Default to the composite declaration's access
	compositeAccess := checker.accessFromAstAccess(compositeDeclaration.DeclarationAccess())

	// TODO: support multiple overloaded initializers
	if len(initializers) > 0 {
		firstInitializer := initializers[0]
		astAccess := firstInitializer.DeclarationAccess()

		// Only consider the initializer's access if it is explicitly specified.
		// An unspecified access defaults to the composite's access.
		if astAccess != ast.AccessNotSpecified {
			initAccess := checker.accessFromAstAccess(astAccess)

			// Use the initializer's access if it is more restrictive than the composite's access
			if !initAccess.PermitsAccess(compositeAccess) {
				return initAccess
			}
		}
	}

	return compositeAccess
}

func (checker *Checker) initializerParameters(initializers []*ast.SpecialFunctionDeclaration) []Parameter {
	// TODO: support multiple overloaded initializers
	var parameters []Parameter

	initializerCount := len(initializers)
	if initializerCount > 0 {

		firstInitializer := initializers[0]

		parameters = checker.parameters(firstInitializer.FunctionDeclaration.ParameterList)

		if initializerCount > 1 {

			secondInitializer := initializers[1]

			previousPos := firstInitializer.StartPosition()
			pos := secondInitializer.StartPosition()

			checker.report(
				&RedeclarationError{
					Kind:        common.DeclarationKindInitializer,
					Name:        common.DeclarationKindInitializer.Keywords(),
					PreviousPos: &previousPos,
					Pos:         pos,
				},
			)

		}
	}
	return parameters
}

func (checker *Checker) explicitInterfaceConformances(
	conformingDeclaration ast.ConformingDeclaration,
	compositeKindedType CompositeKindedType,
) []*InterfaceType {

	var interfaceTypes []*InterfaceType
	seenConformances := map[*InterfaceType]bool{}

	for _, conformance := range conformingDeclaration.ConformanceList() {
		convertedType := checker.ConvertType(conformance)

		if interfaceType, ok := convertedType.(*InterfaceType); ok {
			interfaceTypes = append(interfaceTypes, interfaceType)

			if seenConformances[interfaceType] {
				checker.report(
					&DuplicateConformanceError{
						CompositeKindedType: compositeKindedType,
						InterfaceType:       interfaceType,
						Range:               ast.NewRangeFromPositioned(checker.memoryGauge, conformance.Identifier),
					},
				)
			}

			seenConformances[interfaceType] = true

		} else if !convertedType.IsInvalidType() {
			checker.report(
				&InvalidConformanceError{
					Type:  convertedType,
					Range: ast.NewRangeFromPositioned(checker.memoryGauge, conformance),
				},
			)
		}
	}

	return interfaceTypes
}

func (checker *Checker) enumRawType(declaration *ast.CompositeDeclaration) Type {

	conformanceCount := len(declaration.Conformances)

	// Enums must have exactly one conformance, the raw type

	if conformanceCount == 0 {
		checker.report(
			&MissingEnumRawTypeError{
				Pos: declaration.Identifier.EndPosition(checker.memoryGauge).Shifted(checker.memoryGauge, 1),
			},
		)

		return InvalidType
	}

	// Enums may not conform to interfaces,
	// i.e. only have one conformance, the raw type

	if conformanceCount > 1 {
		secondConformance := declaration.Conformances[1]
		lastConformance := declaration.Conformances[conformanceCount-1]

		checker.report(
			&InvalidEnumConformancesError{
				Range: ast.NewRange(
					checker.memoryGauge,
					secondConformance.StartPosition(),
					lastConformance.EndPosition(checker.memoryGauge),
				),
			},
		)

		// NOTE: do not return, the first conformance should
		// still be considered as a raw type
	}

	// The single conformance is considered the raw type.
	// It must be an `Integer`-subtype for now.

	conformance := declaration.Conformances[0]
	rawType := checker.ConvertType(conformance)

	if !rawType.IsInvalidType() &&
		!IsSameTypeKind(rawType, IntegerType) {

		checker.report(
			&InvalidEnumRawTypeError{
				Type:  rawType,
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, conformance),
			},
		)
	}

	return rawType
}

type compositeConformanceCheckOptions struct {
	checkMissingMembers bool
}

// checkCompositeLikeConformance checks if the given composite declaration with the given composite type
// conforms to the specified interface type.
//
// inheritedMembers is an "input/output parameter":
// It tracks which members were inherited from the interface.
// It allows tracking this across conformance checks of multiple interfaces.
func (checker *Checker) checkCompositeLikeConformance(
	compositeDeclaration ast.CompositeLikeDeclaration,
	compositeType *CompositeType,
	conformance *InterfaceType,
	conformanceChainRoot *InterfaceType,
	options compositeConformanceCheckOptions,
	inheritedMembers map[string][]*Member,
	defaultFunctions map[string]struct{},
) {

	var missingMembers []*Member
	var memberMismatches []MemberMismatch
	var missingNestedCompositeTypes []*CompositeType
	var initializerMismatch *InitializerMismatch

	// Ensure the composite kinds match, e.g. a structure shouldn't be able
	// to conform to a resource interface
	checker.checkConformanceKindMatch(compositeDeclaration, compositeType, conformance)

	// Check initializer requirement

	// TODO: add support for overloaded initializers

	if conformance.InitializerParameters != nil {

		initializerType := NewSimpleFunctionType(
			compositeType.ConstructorPurity,
			compositeType.ConstructorParameters,
			VoidTypeAnnotation,
		)
		interfaceInitializerType := NewSimpleFunctionType(
			conformance.InitializerPurity,
			conformance.InitializerParameters,
			VoidTypeAnnotation,
		)

		// TODO: subtype?
		if !initializerType.Equal(interfaceInitializerType) {
			initializerMismatch = &InitializerMismatch{
				CompositePurity:     compositeType.ConstructorPurity,
				InterfacePurity:     conformance.InitializerPurity,
				CompositeParameters: compositeType.ConstructorParameters,
				InterfaceParameters: conformance.InitializerParameters,
			}
		}
	}

	// Determine missing members and member conformance

	conformance.Members.Foreach(func(name string, interfaceMember *Member) {

		// Conforming types do not provide a concrete member
		// for the member in the interface if it is predeclared

		if interfaceMember.Predeclared {
			return
		}

		compositeMember, hasImplementation := compositeType.Members.Get(name)
		if hasImplementation {
			// If the composite member exists, check if it satisfies the interface's member requirement.
			if !checker.memberSatisfied(
				compositeMember,
				interfaceMember,
				memberRelationshipInherited, // checking member from composite, not a sibling
			) {
				memberMismatches = append(
					memberMismatches,
					MemberMismatch{
						CompositeMember: compositeMember,
						InterfaceMember: interfaceMember,
					},
				)
			}
		}

		// Check member conflicts for inherited members, even if there is an
		// implementation in the concrete type.
		// This is to validate whether the inherited members (siblings) have matching members.

		if options.checkMissingMembers {

			existingMembers, ok := inheritedMembers[name]
			if ok {
				var hasConflicts bool
				hasConflicts, memberMismatches = checker.checkInheritedMemberConflicts(
					compositeDeclaration,
					existingMembers,
					interfaceMember,
					compositeType,
					memberMismatches,
					hasImplementation,
				)

				if hasConflicts {
					return
				}
			}

			existingMembers = append(existingMembers, interfaceMember)
			inheritedMembers[name] = existingMembers

			// If the concrete type doesn't have an implementation,
			// and also have no default implementation coming from interfaces,
			// then mark it as a missing member.
			if !hasImplementation {
				if _, ok := defaultFunctions[name]; !ok {
					missingMembers = append(missingMembers, interfaceMember)
				}
			}
		}
	})

	if len(missingMembers) > 0 ||
		len(memberMismatches) > 0 ||
		len(missingNestedCompositeTypes) > 0 ||
		initializerMismatch != nil {

		checker.report(
			&ConformanceError{
				CompositeDeclaration:        compositeDeclaration,
				CompositeType:               compositeType,
				InterfaceType:               conformanceChainRoot,
				Pos:                         compositeDeclaration.DeclarationIdentifier().Pos,
				InitializerMismatch:         initializerMismatch,
				MissingMembers:              missingMembers,
				MemberMismatches:            memberMismatches,
				MissingNestedCompositeTypes: missingNestedCompositeTypes,
				NestedInterfaceType:         conformance,
			},
		)
	}

}

// checkInheritedMemberConflicts checks for the validity among the inherited members.
// (i.e: compare inherited member vs other inherited members)
func (checker *Checker) checkInheritedMemberConflicts(
	compositeDeclaration ast.CompositeLikeDeclaration,
	existingInheritedMembers []*Member,
	newInheritedMember *Member,
	compositeType *CompositeType,
	memberMismatches []MemberMismatch,
	concreteTypeHasImplementation bool,
) (hasConflicts bool, _ []MemberMismatch) {

	errorRange := ast.NewRangeFromPositioned(checker.memoryGauge, compositeDeclaration.DeclarationIdentifier())

	for _, existingInheritedMember := range existingInheritedMembers {
		if !checker.memberSatisfied(
			newInheritedMember,
			existingInheritedMember,
			memberRelationshipSibling, // conflicting member is a sibling coming from another interface
		) {
			memberMismatches = append(
				memberMismatches,
				MemberMismatch{
					CompositeMember: newInheritedMember,
					InterfaceMember: existingInheritedMember,
				},
			)
		}

		// If the concrete type has an implementation, then it doesn't matter
		// even if there are more than multiple inherited default implementations.
		// Otherwise, it is ambiguous to have two or more default impls.
		// If so, report an error.
		if !concreteTypeHasImplementation &&
			newInheritedMember.HasImplementation && existingInheritedMember.HasImplementation {
			checker.report(
				&MultipleInterfaceDefaultImplementationsError{
					CompositeKindedType: compositeType,
					Member:              newInheritedMember,
					Range:               errorRange,
				},
			)

			return true, memberMismatches
		}
	}

	return false, memberMismatches
}

// checkConformanceKindMatch ensures the composite kinds match.
// e.g. a structure shouldn't be able to conform to a resource interface.
func (checker *Checker) checkConformanceKindMatch(
	conformingDeclaration ast.ConformingDeclaration,
	compositeKindedType CompositeKindedType,
	interfaceConformance *InterfaceType,
) {

	// Check if the conformance kind matches the declaration type's kind.
	if interfaceConformance.CompositeKind == compositeKindedType.GetCompositeKind() {
		return
	}

	// For attachments, check if the conformance kind matches the base type's kind.
	if compositeType, ok := compositeKindedType.(*CompositeType); ok &&
		interfaceConformance.CompositeKind == compositeType.getBaseCompositeKind() {
		return
	}

	// If not a match, then report an error.

	var compositeKindMismatchIdentifier *ast.Identifier

	conformances := conformingDeclaration.ConformanceList()

	if len(conformances) == 0 {
		// If there are no explicit conformances, log the error at the declaration identifier
		compositeKindMismatchIdentifier = conformingDeclaration.DeclarationIdentifier()
	} else {
		// Otherwise, find the conformance which resulted in the mismatch,
		// and log the error there.
		for _, conformance := range conformances {
			// If the conformance-type-name is a single identifier, e.g: `A`
			// (i.e: type is defined in the same contract),
			// then compare with that single identifier.
			if len(conformance.NestedIdentifiers) == 0 &&
				conformance.Identifier.Identifier == interfaceConformance.Identifier {
				compositeKindMismatchIdentifier = &conformance.Identifier
				break
			} else {
				// Otherwise: If the conformance-type-name has nested identifiers, e.g: `A.B`
				// (i.e: type is defined in a different contract),
				// then compare with the nested identifiers.
				for _, identifier := range conformance.NestedIdentifiers {
					if identifier.Identifier == interfaceConformance.Identifier {
						compositeKindMismatchIdentifier = &conformance.Identifier
						break
					}
				}
			}
		}
	}

	// For some reason, if it couldn't find the identifier that doesn't match AND,
	// if there were no previous errors reported either, then report and error to be safe.
	if compositeKindMismatchIdentifier == nil {
		if len(checker.errors) != 0 {
			return
		}

		compositeKindMismatchIdentifier = conformingDeclaration.DeclarationIdentifier()
	}

	checker.report(
		&CompositeKindMismatchError{
			ExpectedKind: compositeKindedType.GetCompositeKind(),
			ActualKind:   interfaceConformance.CompositeKind,
			Range:        ast.NewRangeFromPositioned(checker.memoryGauge, compositeKindMismatchIdentifier),
		},
	)
}

// memberSatisfied checks whether the composite member satisfies the interface member.
//
// `relationship` indicates the relationship between the `currentMember` (coming from type T1)
// and the `inheritedMember` (coming from type T2).
//
// For example, consider the following code:
//
//	interface I1 {
//	  fun foo(): Int
//	}
//
//	interface I2 {
//	  fun foo(): Int
//	}
//
//	interface I3: I1 {
//	  fun foo(): Int
//	}
//
//	struct S: I1, I2 {
//	  fun foo(): Int {
//	    return 42
//	  }
//	}
//
// Here, when checking if `S.foo` satisfies `I1.foo`, relationship is memberRelationshipInherited.
// When checking if `I3.foo` satisfies `I1.foo`, relationship is memberRelationshipInherited.
// When checking if `I1.foo` satisfies `I2.foo` or `I2.foo` satisfies `I1.foo`, relationship is memberRelationshipSibling.
func (checker *Checker) memberSatisfied(
	currentMember, inheritedMember *Member,
	relationship memberRelationship,
) bool {

	// Check declaration kind
	if currentMember.DeclarationKind != inheritedMember.DeclarationKind {
		return false
	}

	// Check type

	currentMemberType := currentMember.TypeAnnotation.Type
	inheritedMemberType := inheritedMember.TypeAnnotation.Type

	if !currentMemberType.IsInvalidType() &&
		!inheritedMemberType.IsInvalidType() {

		switch inheritedMember.DeclarationKind {
		case common.DeclarationKindField:
			// If the member is just a field, check the types are equal

			// TODO: subtype?
			if !currentMemberType.Equal(inheritedMemberType) {
				return false
			}

		case common.DeclarationKindFunction:
			// If the member is a function, check that the argument labels are equal,
			// the parameter types are equal (they are invariant),
			// and that the return types
			// - are subtypes (the return type is covariant) when inherited,
			// - are equal (the return type is invariant) when siblings.
			//
			// This is different from subtyping for functions,
			// where argument labels are not considered,
			// and parameters are contravariant.

			inheritedFunctionType, inheritedMemberIsFunction := inheritedMemberType.(*FunctionType)
			currentFunctionType, currentMemberIsFunction := currentMemberType.(*FunctionType)

			if !inheritedMemberIsFunction || !currentMemberIsFunction {
				return false
			}

			if !inheritedFunctionType.HasSameArgumentLabels(currentFunctionType) {
				return false
			}

			// Functions are invariant in their parameter types

			for i, subParameter := range currentFunctionType.Parameters {
				superParameter := inheritedFunctionType.Parameters[i]
				if !subParameter.TypeAnnotation.Type.
					Equal(superParameter.TypeAnnotation.Type) {

					return false
				}
			}

			// Function return types
			// - are invariant if they're siblings and one of them has an implementation (default function),
			// - are covariant otherwise

			currentFunctionReturnType := currentFunctionType.ReturnTypeAnnotation.Type
			inheritedFunctionReturnType := inheritedFunctionType.ReturnTypeAnnotation.Type

			if currentFunctionReturnType != nil &&
				inheritedFunctionReturnType != nil {

				switch relationship {
				case memberRelationshipInherited:
					// For inherited members, current return type must be a subtype of the
					// inherited function's return type (but NOT vice-versa).
					if !IsSubType(currentFunctionReturnType, inheritedFunctionReturnType) {
						return false
					}

				case memberRelationshipSibling:
					switch {
					case currentMember.HasImplementation && inheritedMember.HasImplementation:
						if !currentFunctionReturnType.Equal(inheritedFunctionReturnType) {
							return false
						}

					case currentMember.HasImplementation:
						if !IsSubType(currentFunctionReturnType, inheritedFunctionReturnType) {
							return false
						}

					case inheritedMember.HasImplementation:
						if !IsSubType(inheritedFunctionReturnType, currentFunctionReturnType) {
							return false
						}

					default:
						// For siblings, order shouldn't matter.
						// Only requirement is that one function return type  must be a
						// subtype of the other.
						if !IsSubType(currentFunctionReturnType, inheritedFunctionReturnType) &&
							!IsSubType(inheritedFunctionReturnType, currentFunctionReturnType) {
							return false
						}
					}

				default:
					panic(errors.NewUnreachableError())
				}
			}

			if (currentFunctionReturnType != nil &&
				inheritedFunctionReturnType == nil) ||
				(currentFunctionReturnType == nil &&
					inheritedFunctionReturnType != nil) {

				return false
			}

			// Function purity
			// - is invariant if they're siblings and one of them has an implementation (default function),
			// - is covariant otherwise

			switch relationship {
			case memberRelationshipInherited:
				// For inherited members, current function purity must be a sub-set of the
				// inherited function's purity (but NOT vice-versa).
				if currentFunctionType.Purity != inheritedFunctionType.Purity &&
					currentFunctionType.Purity != FunctionPurityView {

					return false
				}
			case memberRelationshipSibling:
				switch {
				case currentMember.HasImplementation && inheritedMember.HasImplementation:
					if currentFunctionType.Purity != inheritedFunctionType.Purity {
						return false
					}

				case currentMember.HasImplementation:
					if currentFunctionType.Purity != inheritedFunctionType.Purity &&
						currentFunctionType.Purity != FunctionPurityView {

						return false
					}

				case inheritedMember.HasImplementation:
					if currentFunctionType.Purity != inheritedFunctionType.Purity &&
						inheritedFunctionType.Purity != FunctionPurityView {

						return false
					}

				default:
					// For siblings, order shouldn't matter.
					// Only requirement is that atleast one function's purity must be a
					// sub-set of the other.
					if currentFunctionType.Purity != inheritedFunctionType.Purity &&
						currentFunctionType.Purity != FunctionPurityView &&
						inheritedFunctionType.Purity != FunctionPurityView {

						return false
					}
				}
			default:
				panic(errors.NewUnreachableError())
			}
		}
	}

	// Check variable kind

	if inheritedMember.VariableKind != ast.VariableKindNotSpecified &&
		currentMember.VariableKind != inheritedMember.VariableKind {

		return false
	}

	// Check access

	effectiveInterfaceMemberAccess := checker.effectiveInterfaceMemberAccess(inheritedMember.Access)
	effectiveCompositeMemberAccess := checker.EffectiveCompositeMemberAccess(currentMember.Access)

	return effectiveCompositeMemberAccess.Equal(effectiveInterfaceMemberAccess)
}

func CompositeLikeConstructorType(
	elaboration *Elaboration,
	compositeDeclaration ast.CompositeLikeDeclaration,
	compositeType *CompositeType,
) (
	constructorFunctionType *FunctionType,
	argumentLabels []string,
) {

	constructorFunctionType = compositeType.ConstructorFunctionType()

	// TODO: support multiple overloaded initializers

	initializers := compositeDeclaration.DeclarationMembers().Initializers()
	if len(initializers) > 0 {
		firstInitializer := initializers[0]

		argumentLabels = firstInitializer.
			FunctionDeclaration.
			ParameterList.
			EffectiveArgumentLabels()

		// NOTE: Don't use `constructorFunctionType`, as it has a return type.
		//   The initializer itself has a `Void` return type.

		elaboration.SetConstructorFunctionType(
			firstInitializer,
			&FunctionType{
				IsConstructor:        true,
				Parameters:           constructorFunctionType.Parameters,
				ReturnTypeAnnotation: VoidTypeAnnotation,
			},
		)
	}

	return constructorFunctionType, argumentLabels
}

func (checker *Checker) defaultMembersAndOrigins(
	allMembers *ast.Members,
	containerType Type,
	containerKind ContainerKind,
	containerDeclarationKind common.DeclarationKind,
) (
	members *StringMemberOrderedMap,
	fieldNames []string,
	origins map[string]*Origin,
) {
	fields := allMembers.Fields()
	functions := allMembers.Functions()

	// Enum cases are invalid
	enumCases := allMembers.EnumCases()
	if len(enumCases) > 0 && containerDeclarationKind != common.DeclarationKindUnknown {
		checker.report(
			&InvalidEnumCaseError{
				ContainerDeclarationKind: containerDeclarationKind,
				Range:                    ast.NewRangeFromPositioned(checker.memoryGauge, enumCases[0]),
			},
		)
	}

	requireVariableKind := containerKind != ContainerKindInterface
	requireNonPrivateMemberAccess := containerKind == ContainerKindInterface

	memberCount := len(fields) + len(functions)
	members = &StringMemberOrderedMap{}
	if checker.PositionInfo != nil {
		origins = make(map[string]*Origin, memberCount)
	}

	predeclaredMembers := checker.predeclaredMembers(containerType)
	predeclaredMemberNames := make(map[string]struct{}, len(predeclaredMembers))
	for _, predeclaredMember := range predeclaredMembers {
		name := predeclaredMember.Identifier.Identifier
		predeclaredMemberNames[name] = struct{}{}
	}

	var nestedTypes *StringTypeOrderedMap
	if containerType, ok := containerType.(ContainerType); ok {
		nestedTypes = containerType.GetNestedTypes()
	}

	checkRedeclaration := func(
		identifier ast.Identifier,
		declarationKind common.DeclarationKind,
		isPredeclared bool,
	) bool {
		name := identifier.Identifier

		if !isPredeclared {
			if _, ok := predeclaredMemberNames[name]; ok {
				checker.report(
					&InvalidDeclarationError{
						Identifier: identifier.Identifier,
						Kind:       declarationKind,
						Range:      ast.NewRangeFromPositioned(checker.memoryGauge, identifier),
					},
				)
				return false
			}
		}

		if nestedTypes != nil {
			if _, ok := nestedTypes.Get(name); ok {
				// TODO: provide previous position
				checker.report(
					&RedeclarationError{
						Name: name,
						Kind: declarationKind,
						Pos:  identifier.Pos,
					},
				)

				return false
			}
		}

		return true
	}

	// declare all predeclared members (built-in functions and fields)
	for _, predeclaredMember := range predeclaredMembers {
		identifier := predeclaredMember.Identifier
		name := identifier.Identifier
		declarationKind := predeclaredMember.DeclarationKind

		if !checkRedeclaration(
			identifier,
			declarationKind,
			true,
		) {
			continue
		}

		members.Set(name, predeclaredMember)

		if declarationKind == common.DeclarationKindField {
			fieldNames = append(fieldNames, name)
		}
	}

	// declare a member for each field
	for _, field := range fields {

		if !checkRedeclaration(
			field.Identifier,
			field.DeclarationKind(),
			false,
		) {
			continue
		}

		identifier := field.Identifier.Identifier

		fieldNames = append(fieldNames, identifier)

		fieldAccess := checker.accessFromAstAccess(field.Access)

		fieldTypeAnnotation := checker.ConvertTypeAnnotation(field.TypeAnnotation)
		checker.checkTypeAnnotation(fieldTypeAnnotation, field.TypeAnnotation)

		const declarationKind = common.DeclarationKindField

		effectiveAccess := checker.effectiveMemberAccess(fieldAccess, containerKind)

		if requireNonPrivateMemberAccess &&
			effectiveAccess.Equal(PrimitiveAccess(ast.AccessSelf)) {

			checker.report(
				&InvalidAccessModifierError{
					DeclarationKind: declarationKind,
					Access:          fieldAccess,
					Explanation:     "private fields can never be used",
					Pos:             field.StartPos,
				},
			)
		}

		checker.checkStaticModifier(field.IsStatic(), field.Identifier)
		checker.checkNativeModifier(field.IsNative(), field.Identifier)

		members.Set(
			identifier,
			&Member{
				ContainerType:   containerType,
				Access:          fieldAccess,
				Identifier:      field.Identifier,
				DeclarationKind: declarationKind,
				TypeAnnotation:  fieldTypeAnnotation,
				VariableKind:    field.VariableKind,
				DocString:       field.DocString,
			})

		if checker.PositionInfo != nil && origins != nil {
			origins[identifier] =
				checker.recordFieldDeclarationOrigin(
					field.Identifier,
					fieldTypeAnnotation.Type,
					field.DocString,
				)
		}

		if requireVariableKind &&
			field.VariableKind == ast.VariableKindNotSpecified {

			checker.report(
				&InvalidFieldVariableKindError{
					Kind:  field.VariableKind,
					Range: ast.NewRangeFromPositioned(checker.memoryGauge, field.Identifier),
				},
			)
		}
	}

	// declare a member for each function
	for _, function := range functions {

		if !checkRedeclaration(
			function.Identifier,
			function.DeclarationKind(),
			false,
		) {
			continue
		}

		identifier := function.Identifier.Identifier

		functionAccess := checker.accessFromAstAccess(function.Access)

		functionType := checker.functionType(
			function.IsNative(),
			function.Purity,
			function.TypeParameterList,
			function.ParameterList,
			function.ReturnTypeAnnotation,
		)

		checker.Elaboration.SetFunctionDeclarationFunctionType(function, functionType)

		argumentLabels := function.ParameterList.EffectiveArgumentLabels()

		fieldTypeAnnotation := NewTypeAnnotation(functionType)

		const declarationKind = common.DeclarationKindFunction

		effectiveAccess := checker.effectiveMemberAccess(functionAccess, containerKind)

		if requireNonPrivateMemberAccess &&
			effectiveAccess.Equal(PrimitiveAccess(ast.AccessSelf)) {

			checker.report(
				&InvalidAccessModifierError{
					DeclarationKind: declarationKind,
					Access:          functionAccess,
					Explanation:     "private functions can never be used",
					Pos:             function.StartPos,
				},
			)
		}

		hasImplementation := function.FunctionBlock.HasStatements()
		hasConditions := function.FunctionBlock.HasConditions()

		members.Set(
			identifier,
			&Member{
				ContainerType:     containerType,
				Access:            functionAccess,
				Identifier:        function.Identifier,
				DeclarationKind:   declarationKind,
				TypeAnnotation:    fieldTypeAnnotation,
				VariableKind:      ast.VariableKindConstant,
				ArgumentLabels:    argumentLabels,
				DocString:         function.DocString,
				HasImplementation: hasImplementation,
				HasConditions:     hasConditions,
			})

		if checker.PositionInfo != nil && origins != nil {
			origins[identifier] = checker.recordFunctionDeclarationOrigin(function, functionType)
		}
	}

	return members, fieldNames, origins
}

func (checker *Checker) eventMembersAndOrigins(
	initializer *ast.SpecialFunctionDeclaration,
	containerType *CompositeType,
) (
	members *StringMemberOrderedMap,
	fieldNames []string,
	origins map[string]*Origin,
) {
	parameters := initializer.FunctionDeclaration.ParameterList.Parameters

	members = &StringMemberOrderedMap{}

	if checker.PositionInfo != nil {
		origins = make(map[string]*Origin, len(parameters))
	}

	for i, parameter := range parameters {
		typeAnnotation := containerType.ConstructorParameters[i].TypeAnnotation

		identifier := parameter.Identifier

		fieldNames = append(fieldNames, identifier.Identifier)

		members.Set(
			identifier.Identifier,
			&Member{
				ContainerType:   containerType,
				Access:          PrimitiveAccess(ast.AccessAll),
				Identifier:      identifier,
				DeclarationKind: common.DeclarationKindField,
				TypeAnnotation:  typeAnnotation,
				VariableKind:    ast.VariableKindConstant,
			})

		if checker.PositionInfo != nil && origins != nil {
			origins[identifier.Identifier] =
				checker.recordFieldDeclarationOrigin(
					identifier,
					typeAnnotation.Type,
					"",
				)
		}
	}

	return
}

const EnumRawValueFieldName = "rawValue"
const enumRawValueFieldDocString = `
The raw value of the enum case
`

func (checker *Checker) enumMembersAndOrigins(
	allMembers *ast.Members,
	containerType *CompositeType,
	containerDeclarationKind common.DeclarationKind,
) (
	members *StringMemberOrderedMap,
	fieldNames []string,
	origins map[string]*Origin,
) {
	for _, declaration := range allMembers.Declarations() {

		// Enum declarations may only contain enum cases

		enumCase, ok := declaration.(*ast.EnumCaseDeclaration)
		if !ok {
			checker.report(
				&InvalidNonEnumCaseError{
					ContainerDeclarationKind: containerDeclarationKind,
					Range:                    ast.NewRangeFromPositioned(checker.memoryGauge, declaration),
				},
			)
			continue
		}

		// Enum cases must be effectively public
		enumAccess := checker.accessFromAstAccess(enumCase.Access)

		if !checker.EffectiveCompositeMemberAccess(enumAccess).Equal(PrimitiveAccess(ast.AccessAll)) {
			checker.report(
				&InvalidAccessModifierError{
					DeclarationKind: enumCase.DeclarationKind(),
					Access:          enumAccess,
					Explanation:     "enum cases must be public",
					Pos:             enumCase.StartPos,
				},
			)
		}
	}

	// Members of the enum type are *not* the enum cases!
	// Each individual enum case is an instance of the enum type,
	// so only has a single member, the raw value field

	members = &StringMemberOrderedMap{}
	members.Set(
		EnumRawValueFieldName,
		&Member{
			ContainerType: containerType,
			Access:        PrimitiveAccess(ast.AccessAll),
			Identifier: ast.NewIdentifier(
				checker.memoryGauge,
				EnumRawValueFieldName,
				ast.EmptyPosition,
			),
			DeclarationKind: common.DeclarationKindField,
			TypeAnnotation:  NewTypeAnnotation(containerType.EnumRawType),
			VariableKind:    ast.VariableKindConstant,
			DocString:       enumRawValueFieldDocString,
		})

	// No origins available for the only member which was declared above

	origins = map[string]*Origin{}

	// Gather the field names from the members declared above

	members.Foreach(func(name string, member *Member) {
		if member.DeclarationKind == common.DeclarationKindField {
			fieldNames = append(fieldNames, name)
		}
	})

	return
}

func (checker *Checker) checkDefaultDestroyParamExpressionKind(
	arg ast.Expression,
	containerDeclarationKind common.DeclarationKind,
) {

	rejectReferenceTypedSubExpressions := func(typ Type) {
		if _, isReferenceType := UnwrapOptionalType(typ).(*ReferenceType); isReferenceType {
			checker.report(&DefaultDestroyInvalidArgumentError{
				Range: ast.NewRangeFromPositioned(checker.memoryGauge, arg),
				Kind:  ReferenceTypedMemberAccess,
			})
		}
	}

	switch arg := arg.(type) {
	case *ast.StringExpression,
		*ast.BoolExpression,
		*ast.NilExpression,
		*ast.IntegerExpression,
		*ast.FixedPointExpression,
		*ast.PathExpression:

		break

	case *ast.IdentifierExpression:

		identifier := arg.Identifier.Identifier
		// these are guaranteed to exist at time of destruction, so we allow them
		if identifier == SelfIdentifier {
			break
		}
		if identifier == BaseIdentifier && containerDeclarationKind == common.DeclarationKindAttachment {
			break
		}

		idTypeVariable := checker.typeActivations.Find(identifier)

		// if it's an attachment, then it's also okay
		if idTypeVariable != nil {
			if compositeType, isComposite := idTypeVariable.Type.(*CompositeType); isComposite && compositeType.Kind == common.CompositeKindAttachment {
				break
			}
		}
		checker.report(&DefaultDestroyInvalidArgumentError{
			Range: ast.NewRangeFromPositioned(checker.memoryGauge, arg),
			Kind:  InvalidIdentifier,
		})

	case *ast.MemberExpression:

		memberExpressionInfo, ok := checker.Elaboration.MemberExpressionMemberAccessInfo(arg)
		if !ok {
			panic(errors.NewUnreachableError())
		}

		rejectReferenceTypedSubExpressions(memberExpressionInfo.ResultingType)

		checker.checkDefaultDestroyParamExpressionKind(arg.Expression, containerDeclarationKind)

	case *ast.IndexExpression:

		checker.checkDefaultDestroyParamExpressionKind(arg.TargetExpression, containerDeclarationKind)
		checker.checkDefaultDestroyParamExpressionKind(arg.IndexingExpression, containerDeclarationKind)

		indexExprType, ok := checker.Elaboration.IndexExpressionTypes(arg)
		if !ok {
			return
		}

		// indexing expressions on arrays can fail, and must be disallowed, but
		// indexing expressions on dicts, or composites (for attachments) will return `nil` and thus never fail
		targetExprType := indexExprType.IndexedType
		// `nil` indicates that the index is a type-index (i.e. for an attachment access)
		if targetExprType == nil {
			return
		}

		rejectReferenceTypedSubExpressions(indexExprType.ResultType)

		switch targetExprType := targetExprType.(type) {
		case *DictionaryType:
			return
		case *ReferenceType:
			if _, isDictionaryType := targetExprType.Type.(*DictionaryType); isDictionaryType {
				return
			}
		}

		checker.report(&DefaultDestroyInvalidArgumentError{
			Range: ast.NewRangeFromPositioned(checker.memoryGauge, arg),
			Kind:  NonDictionaryIndexExpression,
		})

	default:

		checker.report(&DefaultDestroyInvalidArgumentError{
			Range: ast.NewRangeFromPositioned(checker.memoryGauge, arg),
			Kind:  InvalidExpression,
		})

	}
}

func (checker *Checker) checkDefaultDestroyEventParam(
	param Parameter,
	eventDeclaration ast.CompositeLikeDeclaration,
	astParam *ast.Parameter,
	containerType EntitlementSupportingType,
	containerDeclaration ast.Declaration,
) {
	paramType := param.TypeAnnotation.Type
	paramDefaultArgument := astParam.DefaultArgument

	// make `self` and `base` available when checking default arguments so the fields of the composite are available
	// as this event is emitted when the resource is destroyed, these values should be fully entitled
	fullyEntitledAccess := containerType.SupportedEntitlements().Access()

	checker.declareSelfValue(
		fullyEntitledAccess,
		containerType,
		containerDeclaration.DeclarationDocString(),
	)

	if compositeContainer, isComposite := containerType.(*CompositeType); isComposite &&
		compositeContainer.Kind == common.CompositeKindAttachment {

		checker.declareBaseValue(
			fullyEntitledAccess,
			compositeContainer.baseType,
			compositeContainer,
			compositeContainer.baseTypeDocString)
	}

	param.DefaultArgument = checker.VisitExpression(paramDefaultArgument, eventDeclaration, paramType)

	// default events must have default arguments for all their parameters; this is enforced in the parser
	// we want to check that these arguments are all either literals or field accesses, and have primitive types
	if !paramType.IsPrimitiveType() {
		checker.report(&DefaultDestroyInvalidParameterError{
			ParamType: paramType,
			Range:     ast.NewRangeFromPositioned(checker.memoryGauge, astParam),
		})
	}

	checker.checkDefaultDestroyParamExpressionKind(paramDefaultArgument, containerDeclaration.DeclarationKind())
}

func (checker *Checker) checkDefaultDestroyEvent(
	eventType *CompositeType,
	eventDeclaration ast.CompositeLikeDeclaration,
	containerType EntitlementSupportingType,
	containerDeclaration ast.Declaration,
) {

	// an event definition always has one "constructor" function in its declaration list
	members := eventDeclaration.DeclarationMembers()
	functions := members.Initializers()
	constructorFunctionParameters := functions[0].FunctionDeclaration.ParameterList.Parameters

	checker.enterValueScope()
	defer checker.leaveValueScope(eventDeclaration.EndPosition, true)

	for index, param := range eventType.ConstructorParameters {
		checker.checkDefaultDestroyEventParam(
			param,
			eventDeclaration,
			constructorFunctionParameters[index],
			containerType,
			containerDeclaration,
		)
	}
}

func (checker *Checker) checkInitializers(
	initializers []*ast.SpecialFunctionDeclaration,
	fields []*ast.FieldDeclaration,
	containerType CompositeKindedType,
	containerDocString string,
	initializerPurity FunctionPurity,
	initializerParameters []Parameter,
	containerKind ContainerKind,
	initializationInfo *InitializationInfo,
) {
	count := len(initializers)

	if count == 0 {
		checker.checkNoInitializerNoFields(fields, containerType, containerKind)
		return
	}

	// TODO: check all initializers:
	//  parameter initializerParameterTypeAnnotations needs to be a slice

	initializer := initializers[0]
	checker.checkSpecialFunction(
		initializer,
		containerType,
		containerDocString,
		initializerPurity,
		initializerParameters,
		containerKind,
		initializationInfo,
	)

	// If the initializer is for an event,
	// ensure all parameters are valid

	if compositeType, ok := containerType.(*CompositeType); ok &&
		compositeType.Kind == common.CompositeKindEvent {

		checker.checkEventParameters(
			initializer.FunctionDeclaration.ParameterList,
			initializerParameters,
		)
	}
}

// checkNoInitializerNoFields checks that if there are no initializers,
// then there should also be no fields. Otherwise, the fields will be uninitialized.
// In interfaces this is allowed.
func (checker *Checker) checkNoInitializerNoFields(
	fields []*ast.FieldDeclaration,
	containerType Type,
	containerKind ContainerKind,
) {
	// If there are no fields, or the container is an interface,
	// no initializer needs to be declared

	if len(fields) == 0 || containerKind == ContainerKindInterface {
		return
	}

	// An initializer should be declared but does not exist.
	// Report an error for the first field

	firstField := fields[0]

	checker.report(
		&MissingInitializerError{
			ContainerType:  containerType,
			FirstFieldName: firstField.Identifier.Identifier,
			FirstFieldPos:  firstField.Identifier.Pos,
		},
	)
}

// checkSpecialFunction checks special functions, like initializers and destructors
func (checker *Checker) checkSpecialFunction(
	specialFunction *ast.SpecialFunctionDeclaration,
	containerType CompositeKindedType,
	containerDocString string,
	purity FunctionPurity,
	parameters []Parameter,
	containerKind ContainerKind,
	initializationInfo *InitializationInfo,
) {
	// NOTE: new activation, so `self`
	// is only visible inside the special function

	checkResourceLoss := containerKind != ContainerKindInterface

	checker.enterValueScope()
	defer checker.leaveValueScope(specialFunction.EndPosition, checkResourceLoss)

	// initializers and destructors are considered fully entitled to their container type
	fnAccess := containerType.SupportedEntitlements().Access()

	checker.declareSelfValue(fnAccess, containerType, containerDocString)

	if containerType.GetCompositeKind() == common.CompositeKindAttachment {
		// attachments cannot be interfaces, so this cast must succeed
		attachmentType, ok := containerType.(*CompositeType)
		if !ok {
			panic(errors.NewUnreachableError())
		}
		// within the constructor, base is unauthorized (unlike self, which remains fully entitled)
		checker.declareBaseValue(
			UnauthorizedAccess,
			attachmentType.baseType,
			attachmentType,
			attachmentType.baseTypeDocString)
	}

	functionType := NewSimpleFunctionType(
		purity,
		parameters,
		VoidTypeAnnotation,
	)

	checker.Elaboration.SetFunctionDeclarationFunctionType(specialFunction.FunctionDeclaration, functionType)

	// The access modifier of a special function is otherwise ignored
	// (e.g. initializers are considered fully entitled to their container type),
	// but a mapping access modifier is still invalid:
	// mapping access may only be used on fields.
	//
	// Skip events: their initializer is synthesized by the parser
	// from the event declaration, including its access modifier,
	// which was already checked on the event declaration itself.
	compositeKind := containerType.GetCompositeKind()
	if compositeKind != common.CompositeKindEvent {
		declaredAccess := checker.accessFromAstAccess(specialFunction.FunctionDeclaration.Access)
		if _, ok := declaredAccess.(*EntitlementMapAccess); ok {
			checker.checkEntitlementMapAccess(
				functionType,
				&compositeKind,
				specialFunction.DeclarationKind(),
				specialFunction.StartPosition(),
			)
		}
	}

	checker.checkFunction(
		specialFunction.FunctionDeclaration.ParameterList,
		nil,
		fnAccess,
		functionType,
		specialFunction.FunctionDeclaration.FunctionBlock,
		true,
		initializationInfo,
		checkResourceLoss,
	)

	if containerKind == ContainerKindComposite {
		compositeType, ok := containerType.(*CompositeType)
		if !ok {
			// we just checked that the container was a composite
			panic(errors.NewUnreachableError())
		}

		// Event declarations have an empty initializer as it is synthesized
		if compositeType.Kind != common.CompositeKindEvent &&
			specialFunction.FunctionDeclaration.FunctionBlock == nil {

			checker.report(
				&MissingFunctionBodyError{
					Pos: specialFunction.EndPosition(checker.memoryGauge),
				},
			)
		}
	}
}

func (checker *Checker) checkCompositeFunctions(
	functions []*ast.FunctionDeclaration,
	selfType *CompositeType,
	selfDocString string,
) {
	for _, function := range functions {
		// NOTE: new activation, as function declarations
		// shouldn't be visible in other function declarations,
		// and `self` is only visible inside function

		func() {
			checker.enterValueScope()
			defer checker.leaveValueScope(function.EndPosition, true)

			fnAccess := checker.effectiveMemberAccess(checker.accessFromAstAccess(function.Access), ContainerKindComposite)
			// all non-entitlement functions produce unauthorized references in attachments
			if fnAccess.IsPrimitiveAccess() {
				fnAccess = UnauthorizedAccess
			}

			checker.declareSelfValue(fnAccess, selfType, selfDocString)
			if selfType.GetCompositeKind() == common.CompositeKindAttachment {
				checker.declareBaseValue(
					fnAccess,
					selfType.baseType,
					selfType,
					selfType.baseTypeDocString,
				)
			}

			checker.visitFunctionDeclaration(
				function,
				functionDeclarationOptions{
					mustExit:          true,
					declareFunction:   false,
					checkResourceLoss: true,
				},
				&selfType.Kind,
			)
		}()

		if function.FunctionBlock == nil {
			checker.report(
				&MissingFunctionBodyError{
					Pos: function.EndPosition(checker.memoryGauge),
				},
			)
		}
	}
}

// declares a value one scope lower than the current.
// This is useful particularly in the cases of creating `self`
// and `base` parameters to composite/attachment functions.

func (checker *Checker) declareLowerScopedValue(
	ty Type,
	docString string,
	identifier string,
	kind common.DeclarationKind,
) {

	depth := checker.valueActivations.Depth() + 1

	variable := &Variable{
		Identifier:      identifier,
		Access:          PrimitiveAccess(ast.AccessAll),
		DeclarationKind: kind,
		Type:            ty,
		IsConstant:      true,
		ActivationDepth: depth,
		Pos:             nil,
		DocString:       docString,
	}
	checker.valueActivations.Set(identifier, variable)
	if checker.PositionInfo != nil {
		checker.recordVariableDeclarationOccurrence(identifier, variable)
	}
}

func (checker *Checker) declareSelfValue(fnAccess Access, selfType Type, selfDocString string) {
	// inside of an attachment, self is a reference to the attachment's type, because
	// attachments are never first class values, they must always exist inside references
	switch typedSelfType := selfType.(type) {
	case *CompositeType:
		if typedSelfType.Kind == common.CompositeKindAttachment {
			// the `self` value in an attachment is entitled to the same entitlements required by the containing function
			selfType = NewReferenceType(checker.memoryGauge, fnAccess, typedSelfType)
		}
	case *InterfaceType:
		selfType = NewIntersectionType(
			checker.memoryGauge,
			nil,
			[]*InterfaceType{
				typedSelfType,
			},
		)
	}

	checker.declareLowerScopedValue(selfType, selfDocString, SelfIdentifier, common.DeclarationKindSelf)
}

func (checker *Checker) declareBaseValue(fnAccess Access, baseType Type, attachmentType *CompositeType, superDocString string) {
	if typedBaseType, ok := baseType.(*InterfaceType); ok {
		// we can't actually have a value of an interface type I, so instead we create a value of {I}
		// to be referenced by `base`
		baseType = NewIntersectionType(checker.memoryGauge, nil, []*InterfaceType{typedBaseType})
	}
	// the `base` value in an attachment is entitled to the same entitlements required by the containing function
	base := NewReferenceType(checker.memoryGauge, fnAccess, baseType)
	checker.declareLowerScopedValue(base, superDocString, BaseIdentifier, common.DeclarationKindBase)
}

// checkNestedIdentifiers checks that nested identifiers, i.e. fields, functions,
// and nested interfaces and composites, are unique and aren't named `init`
func (checker *Checker) checkNestedIdentifiers(members *ast.Members) {
	positions := map[string]ast.Position{}

	for _, declaration := range members.Declarations() {

		if _, ok := declaration.(*ast.SpecialFunctionDeclaration); ok {
			continue
		}

		identifier := declaration.DeclarationIdentifier()
		if identifier == nil {
			continue
		}

		checker.checkNestedIdentifier(
			*identifier,
			declaration.DeclarationKind(),
			positions,
		)
	}
}

// checkNestedIdentifier checks that the nested identifier is unique
// and isn't named `init`
func (checker *Checker) checkNestedIdentifier(
	identifier ast.Identifier,
	kind common.DeclarationKind,
	positions map[string]ast.Position,
) {
	name := identifier.Identifier
	pos := identifier.Pos

	// TODO: provide a more helpful error

	switch name {
	case common.DeclarationKindInitializer.Keywords():

		checker.report(
			&InvalidNameError{
				Name: name,
				Pos:  pos,
			},
		)
	}

	if previousPos, ok := positions[name]; ok {
		checker.report(
			&RedeclarationError{
				Name:        name,
				Pos:         pos,
				Kind:        kind,
				PreviousPos: &previousPos,
			},
		)
	} else {
		positions[name] = pos
	}
}

func (checker *Checker) VisitFieldDeclaration(_ *ast.FieldDeclaration) struct{} {
	// NOTE: field type is already checked when determining composite function in `compositeType`

	panic(errors.NewUnreachableError())
}

func (checker *Checker) VisitEnumCaseDeclaration(_ *ast.EnumCaseDeclaration) struct{} {
	// NOTE: already checked when checking the composite

	panic(errors.NewUnreachableError())
}

// checkUnknownSpecialFunctions checks that the special function declarations
// are supported, i.e., they are either initializers or destructors
func (checker *Checker) checkUnknownSpecialFunctions(functions []*ast.SpecialFunctionDeclaration) {
	for _, function := range functions {
		switch function.Kind {
		case common.DeclarationKindInitializer:
			continue

		default:
			checker.report(
				&UnknownSpecialFunctionError{
					Pos: function.FunctionDeclaration.Identifier.Pos,
				},
			)
		}
	}
}

func (checker *Checker) checkSpecialFunctionDefaultImplementation(declaration ast.Declaration, kindName string) {
	for _, specialFunction := range declaration.DeclarationMembers().SpecialFunctions() {
		if !specialFunction.FunctionDeclaration.FunctionBlock.HasStatements() {
			continue
		}

		checker.report(
			&SpecialFunctionDefaultImplementationError{
				Identifier: specialFunction.DeclarationIdentifier(),
				Container:  declaration,
				KindName:   kindName,
			},
		)
	}
}

// checkResourceFieldsInvalidated checks that all resource fields for a container
// type are invalidated.
func (checker *Checker) checkResourceFieldsInvalidated(
	containerType Type,
	members *StringMemberOrderedMap,
) {
	members.Foreach(func(_ string, member *Member) {

		// NOTE: check the of the type annotation, not the type annotation's
		// resource marker: the field could have an incorrect type annotation
		// that is missing the resource marker even though it is required

		if !member.TypeAnnotation.Type.IsResourceType() {
			return
		}

		info := checker.resources.Get(Resource{Member: member})
		if !info.DefinitivelyInvalidated() {
			checker.report(
				&ResourceFieldNotInvalidatedError{
					FieldName: member.Identifier.Identifier,
					Type:      containerType,
					Pos:       member.Identifier.StartPosition(),
				},
			)
		}
	})
}

// checkResourceUseAfterInvalidation checks if a resource (variable or composite member)
// is used after it was previously invalidated (moved or destroyed)
func (checker *Checker) checkResourceUseAfterInvalidation(resource Resource, usePosition ast.HasPosition) {
	resourceInfo := checker.resources.Get(resource)
	invalidation := resourceInfo.Invalidation()
	if invalidation == nil {
		return
	}

	checker.report(
		&ResourceUseAfterInvalidationError{
			Invalidation: *invalidation,
			Range: ast.NewRangeFromPositioned(
				checker.memoryGauge,
				usePosition,
			),
		},
	)
}
