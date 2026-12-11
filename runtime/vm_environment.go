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

package runtime

import (
	"fmt"

	"github.com/onflow/cadence/ast"
	"github.com/onflow/cadence/bbq"
	"github.com/onflow/cadence/bbq/commons"
	"github.com/onflow/cadence/bbq/compiler"
	"github.com/onflow/cadence/bbq/vm"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/errors"
	"github.com/onflow/cadence/interpreter"
	"github.com/onflow/cadence/sema"
	"github.com/onflow/cadence/stdlib"
)

type compiledProgram struct {
	location             common.Location
	program              *bbq.InstructionProgram
	desugaredElaboration *compiler.DesugaredElaboration
}

// vmEnvironmentReconfigured is the portion of vmEnvironment
// that gets reconfigured by vmEnvironment.Configure
type vmEnvironmentReconfigured struct {
	Interface
	storage *Storage
}

type vmEnvironment struct {
	vmEnvironmentReconfigured

	checkingEnvironment *CheckingEnvironment

	config         Config
	VMConfig       *vm.Config
	compilerConfig *compiler.Config

	defaultCompilerBuiltinGlobals *bbq.Activation[compiler.GlobalImport]
	defaultVMBuiltinGlobals       *bbq.Activation[vm.Variable]

	compilerBuiltinGlobalsByLocation map[common.Location]*bbq.Activation[compiler.GlobalImport]
	vmBuiltinGlobalsByLocation       map[common.Location]*bbq.Activation[vm.Variable]

	allDeclaredTypes map[common.TypeID]sema.Type

	*stdlib.SimpleContractAdditionTracker

	deployedContractProgram *Program
}

var _ Environment = &vmEnvironment{}
var _ stdlib.Logger = &vmEnvironment{}
var _ stdlib.RandomGenerator = &vmEnvironment{}
var _ stdlib.BlockAtHeightProvider = &vmEnvironment{}
var _ stdlib.CurrentBlockProvider = &vmEnvironment{}
var _ stdlib.AccountHandler = &vmEnvironment{}
var _ stdlib.AccountCreator = &vmEnvironment{}
var _ stdlib.EventEmitter = &vmEnvironment{}
var _ stdlib.PublicKeyValidator = &vmEnvironment{}
var _ stdlib.PublicKeySignatureVerifier = &vmEnvironment{}
var _ stdlib.BLSPoPVerifier = &vmEnvironment{}
var _ stdlib.BLSPublicKeyAggregator = &vmEnvironment{}
var _ stdlib.BLSSignatureAggregator = &vmEnvironment{}
var _ stdlib.Hasher = &vmEnvironment{}
var _ ArgumentDecoder = &vmEnvironment{}

func newVMEnvironment(config Config) *vmEnvironment {
	// TODO: add support for coverage report
	env := &vmEnvironment{
		config:                        config,
		SimpleContractAdditionTracker: stdlib.NewSimpleContractAdditionTracker(),
	}
	env.checkingEnvironment = newCheckingEnvironment()
	env.VMConfig = env.newVMConfig()
	env.compilerConfig = env.newCompilerConfig()

	env.defaultCompilerBuiltinGlobals = bbq.NewActivation(nil, compiler.DefaultBuiltinGlobals())
	env.defaultVMBuiltinGlobals = bbq.NewActivation(nil, vm.DefaultBuiltinGlobals())

	for _, vmFunction := range stdlib.VMFunctions(env) {
		functionValue := vmFunction.FunctionValue
		qualifiedName := commons.TypeQualifiedName(
			vmFunction.BaseType,
			functionValue.Name,
		)
		env.defineValue(qualifiedName, functionValue)
	}

	for _, vmValue := range stdlib.VMValues(env) {
		env.defineValue(vmValue.Name, vmValue.Value)
	}

	return env
}

func NewBaseVMEnvironment(config Config) *vmEnvironment {
	env := newVMEnvironment(config)
	for _, typeDeclaration := range stdlib.DefaultStandardLibraryTypes {
		env.DeclareType(typeDeclaration, nil)
	}
	for _, valueDeclaration := range stdlib.VMDefaultStandardLibraryValues(env) {
		env.DeclareValue(valueDeclaration, nil)
	}
	return env
}

func NewScriptVMEnvironment(config Config) Environment {
	env := newVMEnvironment(config)
	for _, typeDeclaration := range stdlib.DefaultStandardLibraryTypes {
		env.DeclareType(typeDeclaration, nil)
	}
	for _, valueDeclaration := range stdlib.VMDefaultScriptStandardLibraryValues(env) {
		env.DeclareValue(valueDeclaration, nil)
	}
	return env
}

func (e *vmEnvironment) newVMConfig() *vm.Config {
	conf := vm.NewConfig(nil)
	conf.CompositeTypeHandler = e.loadCompositeType
	conf.InterfaceTypeHandler = e.loadInterfaceType
	conf.EntitlementTypeHandler = e.loadEntitlementType
	conf.EntitlementMapTypeHandler = e.loadEntitlementMapType
	conf.BuiltinGlobalsProvider = e.vmBuiltinGlobals
	conf.ContractValueHandler = e.loadContractValue
	conf.ImportHandler = e.importProgram
	conf.InjectedCompositeFieldsHandler = newInjectedCompositeFieldsHandler(e)
	conf.UUIDHandler = newUUIDHandler(&e.Interface)
	conf.AccountHandlerFunc = e.newAccountValue
	conf.OnEventEmitted = newOnEventEmittedHandler(&e.Interface)
	conf.OnStatement = e.newOnStatementHandler()
	conf.CapabilityBorrowHandler = newCapabilityBorrowHandler(e)
	conf.CapabilityCheckHandler = newCapabilityCheckHandler(e)
	conf.ValidateAccountCapabilitiesGetHandler = newValidateAccountCapabilitiesGetHandler(&e.Interface)
	conf.ValidateAccountCapabilitiesPublishHandler = newValidateAccountCapabilitiesPublishHandler(&e.Interface)
	conf.ElaborationResolver = e.resolveElaboration
	conf.StackDepthLimit = defaultStackDepthLimit

	if interpreter.TracingEnabled {
		conf.Tracer = interpreter.CallbackTracer(newOnRecordTraceHandler(&e.Interface))
	}

	return conf
}

func (e *vmEnvironment) newOnStatementHandler() vm.OnStatementFunc {
	coverageReport := e.config.CoverageReport
	if coverageReport == nil {
		return nil
	}

	// Cache the resolved program AST per location, so that each program is
	// resolved at most once, instead of on every statement.
	programs := map[common.Location]*ast.Program{}

	return func(locationRangeProvider interpreter.LocationRangeProvider) {
		locationRange := locationRangeProvider.LocationRange()
		location := locationRange.Location
		if location == nil || locationRange.HasPosition == nil {
			return
		}

		astProgram, ok := programs[location]
		if !ok {
			program, err := e.loadProgram(location)
			if err == nil &&
				program != nil &&
				program.interpreterProgram != nil {

				astProgram = program.interpreterProgram.Program
			}

			// Store the result (even if nil) to avoid re-resolving.
			programs[location] = astProgram
		}

		line := locationRange.StartPosition().Line

		coverageReport.RecordStatementHit(location, line, astProgram)
	}
}

func (e *vmEnvironment) defineValue(name bbq.CanonicalName, value vm.Value) {

	if e.defaultCompilerBuiltinGlobals.Find(name) == (compiler.GlobalImport{}) {
		e.defaultCompilerBuiltinGlobals.Set(
			name,
			compiler.NewGlobalImport(name),
		)
	}

	variable := interpreter.NewVariableWithValue(nil, value)
	e.defaultVMBuiltinGlobals.Set(name, variable)
}

func (e *vmEnvironment) loadContractValue(
	context *vm.Context,
	location common.Location,
) *interpreter.CompositeValue {
	addressLocation, ok := location.(common.AddressLocation)
	if !ok {
		panic(fmt.Errorf("cannot get contract value for non-address location %T", location))
	}

	contractValue := loadContractValue(
		context,
		addressLocation,
		e.storage,
	)
	if contractValue == nil {
		// The contract has code but no stored value.
		// This happens while the contract is being deployed
		// in the current transaction:
		// its value is not committed yet, so it cannot be used.
		// Fail with a user error instead of returning a nil value
		// that the caller would dereference.
		panic(errors.NewDefaultUserError("failed to load contract: %s", location))
	}
	return contractValue
}

func (e *vmEnvironment) newCompilerConfig() *compiler.Config {
	return &compiler.Config{
		BuiltinGlobalsProvider: e.compilerBuiltinGlobals,
		LocationHandler:        e.ResolveLocation,
		ImportHandler:          e.importProgram,
		ElaborationResolver:    e.loadDesugaredElaboration,
	}
}

func (e *vmEnvironment) Configure(
	runtimeInterface Interface,
	codesAndPrograms CodesAndPrograms,
	storage *Storage,
	memoryGauge common.MemoryGauge,
	computationGauge common.ComputationGauge,
) {
	e.Interface = runtimeInterface
	e.storage = storage
	e.VMConfig.SetStorage(storage)
	e.VMConfig.MemoryGauge = memoryGauge
	e.VMConfig.ComputationGauge = computationGauge
	e.compilerConfig.MemoryGauge = memoryGauge

	e.checkingEnvironment.configure(
		runtimeInterface,
		codesAndPrograms,
		memoryGauge,
	)

	configureVersionedFeatures(runtimeInterface)
}

func (e *vmEnvironment) DeclareValue(valueDeclaration stdlib.StandardLibraryValue, location common.Location) {
	e.checkingEnvironment.declareValue(valueDeclaration, location)

	e.declareCompilerValue(valueDeclaration, location)

	e.declareVMValue(valueDeclaration, location)
}

func (e *vmEnvironment) declareCompilerValue(valueDeclaration stdlib.StandardLibraryValue, location common.Location) {
	compilerBuiltinGlobals := e.getOrCreateCompilerBuiltinGlobals(location)

	canonicalName := commons.TypeQualifiedName(
		valueDeclaration.BaseType,
		valueDeclaration.Name,
	)

	compilerBuiltinGlobals.Set(
		canonicalName,
		compiler.NewGlobalImport(canonicalName),
	)

	for _, function := range compiler.CommonBuiltinTypeBoundFunctions {
		qualifiedFunctionName := commons.TypeQualifiedName(
			valueDeclaration.Type,
			function.Name,
		)
		compilerBuiltinGlobals.Set(
			qualifiedFunctionName,
			compiler.NewGlobalImport(qualifiedFunctionName),
		)
	}
}

func (e *vmEnvironment) declareVMValue(valueDeclaration stdlib.StandardLibraryValue, location common.Location) {
	vmBuiltinGlobals := e.getOrCreateVMBuiltinGlobals(location)

	variable := interpreter.NewVariableWithValue(
		nil,
		valueDeclaration.Value,
	)

	canonicalName := commons.TypeQualifiedName(
		valueDeclaration.BaseType,
		valueDeclaration.Name,
	)

	vmBuiltinGlobals.Set(
		canonicalName,
		variable,
	)

	for _, function := range vm.CommonBuiltinTypeBoundFunctions {
		qualifiedFunctionName := commons.TypeQualifiedName(
			valueDeclaration.Type,
			function.Name,
		)
		variable := interpreter.NewVariableWithValue(
			nil,
			function,
		)
		vmBuiltinGlobals.Set(
			qualifiedFunctionName,
			variable,
		)
	}

}

func (e *vmEnvironment) DeclareType(typeDeclaration stdlib.StandardLibraryType, location common.Location) {
	e.checkingEnvironment.declareType(typeDeclaration, location)
	if e.allDeclaredTypes == nil {
		e.allDeclaredTypes = map[common.TypeID]sema.Type{}
	}
	e.allDeclaredTypes[typeDeclaration.Type.ID()] = typeDeclaration.Type
}

func (e *vmEnvironment) CommitStorageTemporarily(context interpreter.ValueTransferContext) error {
	const commitContractUpdates = false
	return e.storage.Commit(context, commitContractUpdates)
}

func (e *vmEnvironment) EmitEvent(
	context interpreter.ValueExportContext,
	eventType *sema.CompositeType,
	values []interpreter.Value,
) {
	EmitEventFields(
		context,
		eventType,
		values,
		e.Interface.EmitEvent,
	)
}

func (e *vmEnvironment) RecordContractRemoval(location common.AddressLocation) {
	e.storage.recordContractUpdate(location, nil)
}

func (e *vmEnvironment) RecordContractUpdate(
	location common.AddressLocation,
	contractValue *interpreter.CompositeValue,
) {
	e.storage.recordContractUpdate(location, contractValue)
}

func (e *vmEnvironment) ContractUpdateRecorded(location common.AddressLocation) bool {
	return e.storage.contractUpdateRecorded(location)
}

func (e *vmEnvironment) TemporarilyRecordCode(location common.AddressLocation, code []byte) {
	e.checkingEnvironment.temporarilyRecordCode(location, code)
}

func (e *vmEnvironment) ParseAndCheckProgram(
	code []byte,
	location common.Location,
	getAndSetProgram bool,
) (
	*interpreter.Program,
	error,
) {
	return e.checkingEnvironment.ParseAndCheckProgram(code, location, getAndSetProgram)
}

func (e *vmEnvironment) ResolveLocation(
	identifiers []Identifier,
	location Location,
) (
	res []ResolvedLocation,
	err error,
) {
	return e.checkingEnvironment.resolveLocation(identifiers, location)
}

func (e *vmEnvironment) LoadContractValue(
	context interpreter.InvocationContext,
	location common.AddressLocation,
	program *interpreter.Program,
	name string,
	invocation stdlib.DeployedContractConstructorInvocation,
) (
	contract *interpreter.CompositeValue,
	err error,
) {
	compiledProgram := e.compileProgram(
		program,
		location,
	)

	// Temporarily hold on to the compiled program while initializing the contract,
	// so that type loading in loadType is able to load types for the contract program.

	e.deployedContractProgram = &Program{
		interpreterProgram: program,
		compiledProgram:    compiledProgram,
	}
	defer func() {
		e.deployedContractProgram = nil
	}()

	// Important: Run the initializer in a child VM
	// that shares the deploying VM's context,
	// not a new VM with its own fresh context.
	//
	// TODO: vm.NewChildVM is not implemented yet,
	// so this panics and contract deployment fails on the VM until it is.
	deployingContext, ok := context.(*vm.Context)
	if !ok {
		return nil, errors.NewUnexpectedError(
			"cannot load contract value: unexpected invocation context type: %T",
			context,
		)
	}

	childVM, restore := vm.NewChildVM(location, compiledProgram.program, deployingContext)
	defer restore()

	// NOTE: invocation.Address is not needed here, as the initializer of the contract
	// instantiates a new contract value with the address of the contract already (newCompositeAt)
	contract, err = childVM.InitializeContract(location, name, invocation.ConstructorArguments...)

	return
}

func (e *vmEnvironment) newAccountValue(
	context interpreter.AccountCreationContext,
	address interpreter.AddressValue,
) interpreter.Value {
	return stdlib.NewAccountValue(context, e, address)
}

func (e *vmEnvironment) commitStorage(context interpreter.ValueTransferContext) error {
	checkStorageHealth := e.config.AtreeValidationEnabled
	return CommitStorage(context, e.storage, checkStorageHealth)
}

func (e *vmEnvironment) ProgramLog(message string) error {
	return e.Interface.ProgramLog(message)
}

func (e *vmEnvironment) loadProgram(location common.Location) (*Program, error) {

	if e.deployedContractProgram != nil &&
		location == e.deployedContractProgram.compiledProgram.location {

		return e.deployedContractProgram, nil
	}

	const getAndSetProgram = true
	program, err := e.checkingEnvironment.GetProgram(
		location,
		getAndSetProgram,
		importResolutionResults{},
	)
	if err != nil {
		return nil, err
	}

	// If there is a program, but it is not compiled yet, compile it.
	// Directly update the program (pointer), which will also update the program "cache" kept by the embedder.
	if program != nil && program.compiledProgram == nil {
		program.compiledProgram = e.compileProgram(
			program.interpreterProgram,
			location,
		)
	}

	return program, nil
}

func (e *vmEnvironment) loadDesugaredElaboration(location common.Location) (*compiler.DesugaredElaboration, error) {
	program, err := e.loadProgram(location)
	if err != nil {
		return nil, err
	}

	if program == nil {
		return nil, fmt.Errorf("cannot find elaboration for location %v", location)
	}

	return program.compiledProgram.desugaredElaboration, nil
}

func (e *vmEnvironment) loadCompositeType(location common.Location, typeID interpreter.TypeID) *sema.CompositeType {
	ty := e.allDeclaredTypes[typeID]
	if ty != nil {
		return ty.(*sema.CompositeType)
	}

	if _, ok := location.(stdlib.FlowLocation); ok {
		return stdlib.FlowEventTypes[typeID]
	}

	elaboration, err := e.loadDesugaredElaboration(location)
	if err != nil {
		return nil
	}

	compositeType := elaboration.CompositeType(typeID)
	if compositeType != nil {
		return compositeType
	}

	return nil
}

func (e *vmEnvironment) loadInterfaceType(location common.Location, typeID interpreter.TypeID) *sema.InterfaceType {
	ty := e.allDeclaredTypes[typeID]
	if ty != nil {
		return ty.(*sema.InterfaceType)
	}

	elaboration, err := e.loadDesugaredElaboration(location)
	if err != nil {
		return nil
	}

	interfaceType := elaboration.InterfaceType(typeID)
	if interfaceType != nil {
		return interfaceType
	}

	return nil
}

func (e *vmEnvironment) loadEntitlementType(location common.Location, typeID interpreter.TypeID) *sema.EntitlementType {
	ty := e.allDeclaredTypes[typeID]
	if ty != nil {
		return ty.(*sema.EntitlementType)
	}

	elaboration, err := e.loadDesugaredElaboration(location)
	if err != nil {
		return nil
	}

	entitlementType := elaboration.EntitlementType(typeID)
	if entitlementType != nil {
		return entitlementType
	}

	return nil
}

func (e *vmEnvironment) loadEntitlementMapType(location common.Location, typeID interpreter.TypeID) *sema.EntitlementMapType {
	ty := e.allDeclaredTypes[typeID]
	if ty != nil {
		return ty.(*sema.EntitlementMapType)
	}

	elaboration, err := e.loadDesugaredElaboration(location)
	if err != nil {
		return nil
	}

	entitlementMapType := elaboration.EntitlementMapType(typeID)
	if entitlementMapType != nil {
		return entitlementMapType
	}

	return nil
}

func (e *vmEnvironment) compileProgram(
	program *interpreter.Program,
	location common.Location,
) *compiledProgram {
	comp := compiler.NewInstructionCompilerWithConfig(
		program,
		location,
		e.compilerConfig,
	)

	return &compiledProgram{
		location:             location,
		program:              comp.Compile(),
		desugaredElaboration: comp.DesugaredElaboration,
	}
}

func (e *vmEnvironment) importProgram(location common.Location) *bbq.InstructionProgram {
	program, err := e.loadProgram(location)
	if err != nil {
		panic(fmt.Errorf("failed to load program for imported location %s: %w", location, err))
	}

	// Program could be nil, if the loading failed/returned an error on a previous attempt,
	// and the program-cache stored the erroneous (nil) program.
	if program != nil {
		return program.compiledProgram.program
	}

	return nil
}

func (e *vmEnvironment) resolveElaboration(location common.Location) (*sema.Elaboration, error) {
	program, err := e.loadProgram(location)
	if err != nil {
		return nil,
			fmt.Errorf(
				"failed to load program for imported location %s: %w",
				location,
				err,
			)
	}

	elaboration := program.compiledProgram.desugaredElaboration.OriginalElaboration()
	return elaboration, nil
}

func (e *vmEnvironment) newVM(
	location common.Location,
	program *bbq.InstructionProgram,
) *vm.VM {
	return vm.NewVM(
		location,
		program,
		e.VMConfig,
	)
}

func (e *vmEnvironment) getOrCreateCompilerBuiltinGlobals(
	location common.Location,
) *bbq.Activation[compiler.GlobalImport] {
	defaultBaseActivation := e.defaultCompilerBuiltinGlobals
	if location == nil {
		return defaultBaseActivation
	}

	globals := e.compilerBuiltinGlobalsByLocation[location]
	if globals == nil {
		globals = bbq.NewActivation(nil, defaultBaseActivation)
		if e.compilerBuiltinGlobalsByLocation == nil {
			e.compilerBuiltinGlobalsByLocation = map[common.Location]*bbq.Activation[compiler.GlobalImport]{}
		}
		e.compilerBuiltinGlobalsByLocation[location] = globals
	}
	return globals
}

func (e *vmEnvironment) compilerBuiltinGlobals(
	location common.Location,
) (
	globals *bbq.Activation[compiler.GlobalImport],
) {
	globals = e.compilerBuiltinGlobalsByLocation[location]
	if globals == nil {
		globals = e.defaultCompilerBuiltinGlobals
	}
	return
}

func (e *vmEnvironment) getOrCreateVMBuiltinGlobals(
	location common.Location,
) *bbq.Activation[vm.Variable] {
	defaultBaseActivation := e.defaultVMBuiltinGlobals
	if location == nil {
		return defaultBaseActivation
	}

	globals := e.vmBuiltinGlobalsByLocation[location]
	if globals == nil {
		globals = bbq.NewActivation(nil, defaultBaseActivation)
		if e.vmBuiltinGlobalsByLocation == nil {
			e.vmBuiltinGlobalsByLocation = map[common.Location]*bbq.Activation[vm.Variable]{}
		}
		e.vmBuiltinGlobalsByLocation[location] = globals
	}
	return globals
}

func (e *vmEnvironment) vmBuiltinGlobals(
	location common.Location,
) (
	globals *bbq.Activation[vm.Variable],
) {
	globals = e.vmBuiltinGlobalsByLocation[location]
	if globals == nil {
		globals = e.defaultVMBuiltinGlobals
	}
	return
}
