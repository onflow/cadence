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

package runtime_test

import (
	"crypto/sha3"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/onflow/atree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onflow/cadence"
	"github.com/onflow/cadence/bbq/vm"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/interpreter"
	. "github.com/onflow/cadence/runtime"
	"github.com/onflow/cadence/sema"
	"github.com/onflow/cadence/stdlib"
	. "github.com/onflow/cadence/test_utils/common_utils"
	. "github.com/onflow/cadence/test_utils/interpreter_utils"
	. "github.com/onflow/cadence/test_utils/runtime_utils"
)

func TestRuntimeTransactionWithContractDeployment(t *testing.T) {
	skipContractDeploymentOnVM(t)

	t.Parallel()

	type expectation func(t *testing.T, err error, accountCode []byte, events []cadence.Event, expectedEventType cadence.Type)

	expectSuccess := func(t *testing.T, err error, accountCode []byte, events []cadence.Event, expectedEventType cadence.Type) {
		require.NoError(t, err)

		assert.NotNil(t, accountCode)

		require.Len(t, events, 1)

		event := events[0]

		require.Equal(t, event.Type(), expectedEventType)

		expectedCodeHash := sha3.Sum256(accountCode)

		fields := cadence.FieldsMappedByName(event)
		codeHashValue := fields["codeHash"]

		inter := NewTestInterpreter(t)

		require.Equal(t,
			ImportType(inter, codeHashValue.Type()),
			interpreter.ConvertSemaToStaticType(inter, stdlib.AccountEventCodeHashParameter.TypeAnnotation.Type),
		)

		codeHash, err := ImportValue(
			inter,
			nil,
			nil,
			codeHashValue,
			stdlib.HashType,
		)
		require.NoError(t, err)

		actualCodeHash, err := interpreter.ByteArrayValueToByteSlice(
			inter,
			codeHash,
		)
		require.NoError(t, err)

		require.Equal(t, expectedCodeHash[:], actualCodeHash)
	}

	expectFailure := func(expectedErrorMessage string, codesCount, programsCount int) expectation {
		return func(t *testing.T, err error, accountCode []byte, events []cadence.Event, _ cadence.Type) {
			RequireError(t, err)

			var runtimeErr Error
			require.ErrorAs(t, err, &runtimeErr)

			assert.ErrorContains(t, runtimeErr, expectedErrorMessage)

			assert.Len(t, runtimeErr.Codes, codesCount)
			assert.Len(t, runtimeErr.Programs, programsCount)

			assert.Nil(t, accountCode)
			assert.Len(t, events, 0)
		}
	}

	type checkFunc = func(
		t *testing.T,
		err error,
		accountCode []byte,
		events []cadence.Event,
		expectedEventType cadence.Type,
	)

	type testCase struct {
		check         checkFunc
		contract      string
		arguments     []string
		declaredValue stdlib.StandardLibraryValue
	}

	test := func(t *testing.T, test testCase) {

		t.Parallel()

		contractArrayCode := fmt.Sprintf(
			`"%s".decodeHex()`,
			hex.EncodeToString([]byte(test.contract)),
		)

		argumentCode := strings.Join(test.arguments, ", ")
		if len(test.arguments) > 0 {
			argumentCode = ", " + argumentCode
		}

		script := fmt.Appendf(nil,
			`
              transaction {

                  prepare(signer: auth(AddContract) &Account) {
                      signer.contracts.add(name: "Test", code: %s%s)
                  }
              }
            `,
			contractArrayCode,
			argumentCode,
		)

		runtime := NewTestRuntime()

		var accountCode []byte
		var events []cadence.Event

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{{42}}, nil
			},
			OnGetAccountContractCode: func(_ common.AddressLocation) (code []byte, err error) {
				return accountCode, nil
			},
			OnUpdateAccountContractCode: func(_ common.AddressLocation, code []byte) error {
				accountCode = code
				return nil
			},
			OnEmitEvent: func(event cadence.Event) error {
				events = append(events, event)
				return nil
			},
		}

		environment := newTransactionEnvironment()

		if test.declaredValue.Value != nil {
			environment.DeclareValue(
				test.declaredValue,
				nil,
			)
		}

		err := runtime.ExecuteTransaction(
			Script{
				Source: script,
			},
			Context{
				Interface:   runtimeInterface,
				Environment: environment,
				Location:    common.TransactionLocation{},
				UseVM:       *compile,
			},
		)
		exportedEventType := ExportType(
			stdlib.AccountContractAddedEventType,
			map[sema.TypeID]cadence.Type{},
		)
		test.check(t, err, accountCode, events, exportedEventType)
	}

	t.Run("no arguments", func(t *testing.T) {
		test(t, testCase{
			contract: `
              access(all) contract Test {}
            `,
			arguments: []string{},
			check:     expectSuccess,
		})
	})

	t.Run("with argument", func(t *testing.T) {
		test(t, testCase{
			contract: `
              access(all) contract Test {
                  init(_ x: Int) {}
              }
            `,
			arguments: []string{
				`1`,
			},
			check: expectSuccess,
		})
	})

	t.Run("with incorrect argument", func(t *testing.T) {

		expectedErrorMessage := "Execution failed:\n" +
			"error: invalid argument at index 0: expected type `Int`, got `Bool`\n" +
			" --> 0000000000000000000000000000000000000000000000000000000000000000:5:22\n" +
			"  |\n" +
			"5 |                       signer.contracts.add(name: \"Test\", code: \"0a202020202020202020202020202061636365737328616c6c2920636f6e74726163742054657374207b0a202020202020202020202020202020202020696e6974285f20783a20496e7429207b7d0a20202020202020202020202020207d0a202020202020202020202020\".decodeHex(), true)\n" +
			"  |                       ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^\n"

		test(t, testCase{
			contract: `
              access(all) contract Test {
                  init(_ x: Int) {}
              }
            `,
			arguments: []string{
				`true`,
			},
			check: expectFailure(
				expectedErrorMessage,
				2,
				2,
			),
		})
	})

	t.Run("additional argument", func(t *testing.T) {

		expectedErrorMessage := "Execution failed:\n" +
			"error: invalid argument count, too many arguments: expected 0, got 1\n" +
			" --> 0000000000000000000000000000000000000000000000000000000000000000:5:22\n" +
			"  |\n" +
			"5 |                       signer.contracts.add(name: \"Test\", code: \"0a202020202020202020202020202061636365737328616c6c2920636f6e74726163742054657374207b7d0a202020202020202020202020\".decodeHex(), 1)\n" +
			"  |                       ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^\n"

		test(t, testCase{
			contract: `
              access(all) contract Test {}
            `,
			arguments: []string{
				`1`,
			},
			check: expectFailure(
				expectedErrorMessage,
				2,
				2,
			),
		})
	})

	t.Run("additional code which is invalid at top-level", func(t *testing.T) {

		expectedErrorMessage := "Execution failed:\n" +
			"error: cannot deploy invalid contract\n" +
			" --> 0000000000000000000000000000000000000000000000000000000000000000:5:22\n" +
			"  |\n" +
			"5 |                       signer.contracts.add(name: \"Test\", code: \"0a202020202020202020202020202061636365737328616c6c2920636f6e74726163742054657374207b7d0a0a202020202020202020202020202066756e2074657374436173652829207b7d0a202020202020202020202020\".decodeHex())\n" +
			"  |                       ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^\n" +
			"\n" +
			"error: function declarations are not valid at the top-level\n" +
			" --> 2a00000000000000.Test:4:18\n" +
			"  |\n" +
			"4 |               fun testCase() {}\n" +
			"  |                   ^^^^^^^^ move this declaration into a contract\n" +
			"\n" +
			"error: missing access modifier for function\n" +
			" --> 2a00000000000000.Test:4:14\n" +
			"  |\n" +
			"4 |               fun testCase() {}\n" +
			"  |               ^ an access modifier is required for this declaration; add an access modifier, like e.g. `access(all)` or `access(self)`\n" +
			"\n" +
			"  See documentation at: https://cadence-lang.org/docs/language/access-control\n" +
			"\n"

		test(t, testCase{
			contract: `
              access(all) contract Test {}

              fun testCase() {}
            `,
			arguments: []string{},
			check: expectFailure(
				expectedErrorMessage,
				2,
				2,
			),
		})
	})

	t.Run("invalid contract, parsing error", func(t *testing.T) {

		expectedErrorMessage := "Execution failed:\n" +
			"error: cannot deploy invalid contract\n" +
			" --> 0000000000000000000000000000000000000000000000000000000000000000:5:22\n" +
			"  |\n" +
			"5 |                       signer.contracts.add(name: \"Test\", code: \"0a2020202020202020202020202020580a202020202020202020202020\".decodeHex())\n" +
			"  |                       ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^\n" +
			"\n" +
			"error: unexpected token: identifier\n" +
			" --> 2a00000000000000.Test:2:14\n" +
			"  |\n" +
			"2 |               X\n" +
			"  |               ^ check for extra characters, missing semicolons, or incomplete statements\n"

		test(t, testCase{
			contract: `
              X
            `,
			arguments: []string{},
			check: expectFailure(
				expectedErrorMessage,
				2,
				1,
			),
		})
	})

	t.Run("invalid contract, checking error", func(t *testing.T) {
		expectedErrorMessage := "Execution failed:\n" +
			"error: cannot deploy invalid contract\n" +
			" --> 0000000000000000000000000000000000000000000000000000000000000000:5:22\n" +
			"  |\n" +
			"5 |                       signer.contracts.add(name: \"Test\", code: \"0a202020202020202020202020202061636365737328616c6c2920636f6e74726163742054657374207b0a20202020202020202020202020202020202061636365737328616c6c292066756e20746573742829207b2058207d0a20202020202020202020202020207d0a202020202020202020202020\".decodeHex())\n" +
			"  |                       ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^\n" +
			"\n" +
			"error: cannot find variable in this scope: `X`\n" +
			" --> 2a00000000000000.Test:3:43\n" +
			"  |\n" +
			"3 |                   access(all) fun test() { X }\n" +
			"  |                                            ^ not found in this scope; check for typos or declare it\n"

		test(t, testCase{
			contract: `
              access(all) contract Test {
                  access(all) fun test() { X }
              }
            `,
			arguments: []string{},
			check: expectFailure(
				expectedErrorMessage,
				2,
				2,
			),
		})
	})

	t.Run("Path subtype", func(t *testing.T) {
		test(t, testCase{
			contract: `
              access(all) contract Test {
                  init(_ path: StoragePath) {}
              }
            `,
			arguments: []string{
				`/storage/test`,
			},
			check: expectSuccess,
		})
	})

	t.Run("Type confusion", func(t *testing.T) {

		const declaredValueName = `injectedValue`
		test(t, testCase{
			contract: `
              access(all) contract Test {
                  init(_ bool: Bool) {}
              }
            `,
			arguments: []string{
				declaredValueName,
			},
			declaredValue: stdlib.StandardLibraryValue{
				Name:  declaredValueName,
				Type:  sema.IntType,
				Kind:  common.DeclarationKindValue,
				Value: interpreter.TrueValue,
			},
			check: expectFailure(
				"invalid argument type: expected `Int`, got `Bool`",
				1,
				1,
			),
		})
	})
}

func TestRuntimeContractDeploymentInitializerArgument(t *testing.T) {
	skipContractDeploymentOnVM(t)

	t.Parallel()

	runtime := NewTestRuntime()

	addressValue := cadence.BytesToAddress([]byte{0xCA, 0xDE})

	contract := []byte(`
      access(all) contract Test {
          init(arg: {Int: Int}) {
              check(arg)
          }
      }
    `)

	deploy := fmt.Sprintf(
		`
          transaction {
              prepare(signer: auth(Contracts) &Account) {
                  let arg: {Int: Int} = {}
                  signer.contracts.add(name: "Test", code: "%s".decodeHex(), arg: arg)
              }
          }
        `,
		hex.EncodeToString(contract),
	)

	var accountCode []byte

	runtimeInterface := &TestRuntimeInterface{
		OnGetCode: func(_ Location) (bytes []byte, err error) {
			return accountCode, nil
		},
		Storage: NewTestLedger(nil, nil),
		OnGetSigningAccounts: func() ([]Address, error) {
			return []Address{Address(addressValue)}, nil
		},
		OnGetAccountContractCode: func(_ common.AddressLocation) (code []byte, err error) {
			return accountCode, nil
		},
		OnUpdateAccountContractCode: func(_ common.AddressLocation, code []byte) error {
			accountCode = code
			return nil
		},
		OnEmitEvent: func(event cadence.Event) error {
			return nil
		},
	}

	check := func(value interpreter.Value) {
		dictionaryValue, ok := value.(*interpreter.DictionaryValue)
		require.True(t, ok)

		assert.Equal(t,
			atree.ValueID{
				0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0,
				0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x6,
			},
			dictionaryValue.ValueID(),
		)
	}

	transactionEnvironment := newTransactionEnvironment()

	functionType := sema.NewSimpleFunctionType(
		sema.FunctionPurityView,
		[]sema.Parameter{
			{
				Label:      sema.ArgumentLabelNotRequired,
				Identifier: "arg",
				TypeAnnotation: sema.NewTypeAnnotation(
					sema.NewDictionaryType(nil, sema.IntType, sema.IntType),
				),
			},
		},
		sema.VoidTypeAnnotation,
	)

	var function interpreter.FunctionValue

	const functionName = "check"
	if *compile {
		function = vm.NewNativeFunctionValue(
			functionName,
			functionType,
			func(
				_ interpreter.NativeFunctionContext,
				_ interpreter.TypeArgumentsIterator,
				_ interpreter.ArgumentTypesIterator,
				_ interpreter.Value,
				args []interpreter.Value,
			) interpreter.Value {
				check(args[0])
				return interpreter.Void
			},
		)
	} else {
		function = interpreter.NewStaticHostFunctionValue(
			nil,
			functionType,
			func(invocation interpreter.Invocation) interpreter.Value {
				check(invocation.Arguments[0])
				return interpreter.Void
			},
		)
	}

	transactionEnvironment.DeclareValue(
		stdlib.StandardLibraryValue{
			Name:  functionName,
			Type:  functionType,
			Kind:  common.DeclarationKindFunction,
			Value: function,
		},
		nil,
	)

	nextTransactionLocation := NewTransactionLocationGenerator()

	err := runtime.ExecuteTransaction(
		Script{
			Source: []byte(deploy),
		},
		Context{
			Interface:   runtimeInterface,
			Environment: transactionEnvironment,
			Location:    nextTransactionLocation(),
			UseVM:       *compile,
		},
	)
	require.NoError(t, err)
}

func TestRuntimeContractDeploymentInitializerReferenceInvalidation(t *testing.T) {

	t.Parallel()

	// A reference created by code that runs in a contract initializer must be
	// invalidated when the deploying transaction later destroys the referenced
	// resource, just like a reference created in the transaction itself.
	//
	// The initializer receives a function argument
	// and uses it to pass a reference-producing closure back to the transaction.
	// The transaction creates a resource,
	// takes a reference through that closure,
	// destroys the resource,
	// and reads the reference again.
	// The read must abort.
	//
	// The "reference created in transaction" case is the baseline:
	// the closure is defined in the transaction, not the initializer.

	test := func(t *testing.T, referenceCreatedInInitializer bool) {

		t.Parallel()

		runtime := NewTestRuntime()

		// 0x1 defines the resource type, so that both the transaction and the
		// deployed contract can name it.
		library := common.MustBytesToAddress([]byte{0x1})
		// 0x2 deploys the contract with the initializer.
		deployer := common.MustBytesToAddress([]byte{0x2})

		accountCodes := map[common.Location][]byte{}
		var signers []common.Address

		runtimeInterface := &TestRuntimeInterface{
			OnGetCode: func(location Location) ([]byte, error) {
				return accountCodes[location], nil
			},
			Storage: NewTestLedger(nil, nil),
			OnGetSigningAccounts: func() ([]Address, error) {
				return signers, nil
			},
			OnResolveLocation: NewSingleIdentifierLocationResolver(t),
			OnGetAccountContractCode: func(location common.AddressLocation) ([]byte, error) {
				return accountCodes[location], nil
			},
			OnUpdateAccountContractCode: func(location common.AddressLocation, code []byte) error {
				accountCodes[location] = code
				return nil
			},
			OnEmitEvent:  func(_ cadence.Event) error { return nil },
			OnProgramLog: func(_ string) {},
		}

		nextTransactionLocation := NewTransactionLocationGenerator()

		execute := func(source string, ss ...common.Address) error {
			signers = ss
			runtimeInterface.Programs = nil
			return runtime.ExecuteTransaction(
				Script{
					Source: []byte(source),
				},
				Context{
					Interface: runtimeInterface,
					Location:  nextTransactionLocation(),
					UseVM:     *compile,
				},
			)
		}

		const libraryContract = `
          access(all) contract Lib {
              access(all) resource R {
                  access(all) var n: Int
                  init() { self.n = 42 }
              }
              access(all) fun make(): @R {
                  return <- create R()
              }
          }
        `
		err := execute(
			string(DeploymentTransaction("Lib", []byte(libraryContract))),
			library,
		)
		require.NoError(t, err)

		// The initializer passes back a closure that, given a reference to an
		// array of resources, returns a reference to the first element.
		// That element reference is created where the closure runs,
		// in the initializer.
		const contract = `
          import Lib from 0x1

          access(all) contract Test {
              init(receiver: fun(fun(&[Lib.R]): &Lib.R): Void) {
                  receiver(fun (array: &[Lib.R]): &Lib.R {
                      return array[0]
                  })
              }
          }
        `
		contractCode := hex.EncodeToString([]byte(contract))

		var deploy string
		if referenceCreatedInInitializer {
			deploy = fmt.Sprintf(`
              import Lib from 0x1

              transaction {
                  prepare(signer: auth(Contracts) &Account) {
                      var getRef: (fun(&[Lib.R]): &Lib.R)? = nil
                      let receiver = fun (f: fun(&[Lib.R]): &Lib.R): Void {
                          getRef = f
                      }
                      signer.contracts.add(name: "Test", code: "%s".decodeHex(), receiver)

                      let array: @[Lib.R] <- [<- Lib.make()]
                      let arrayRef = &array as &[Lib.R]

                      // Created in the initializer.
                      let ref = getRef!(arrayRef)
                      log(ref.n)

                      destroy array

                      // Must abort: the reference was invalidated by the destroy.
                      log(ref.n)
                  }
              }
            `, contractCode)
		} else {
			deploy = fmt.Sprintf(`
              import Lib from 0x1

              transaction {
                  prepare(signer: auth(Contracts) &Account) {
                      let receiver = fun (f: fun(&[Lib.R]): &Lib.R): Void {}
                      signer.contracts.add(name: "Test", code: "%s".decodeHex(), receiver)

                      let getRef = fun (array: &[Lib.R]): &Lib.R {
                          return array[0]
                      }

                      let array: @[Lib.R] <- [<- Lib.make()]
                      let arrayRef = &array as &[Lib.R]

                      // Created in the transaction.
                      let ref = getRef(arrayRef)
                      log(ref.n)

                      destroy array

                      // Must abort: the reference was invalidated by the destroy.
                      log(ref.n)
                  }
              }
            `, contractCode)
		}

		err = execute(deploy, deployer)
		RequireError(t, err)
		require.ErrorContains(t, err, "has been moved or destroyed")
	}

	// On the compiled VM the closure is not delivered back across the deployment
	// boundary, so this exercises only the interpreter.
	if *compile {
		return
	}

	t.Run("reference created in initializer", func(t *testing.T) {
		test(t, true)
	})

	t.Run("reference created in transaction", func(t *testing.T) {
		test(t, false)
	})
}

func TestRuntimeContractDeploymentNotEffectiveInSameTransaction(t *testing.T) {

	t.Parallel()

	// A deployed contract's initializer runs in a sub-interpreter
	// that shares the deploying transaction's state.
	// The new contract must still not become usable for the rest of that transaction,
	// because its value is not committed until the transaction completes.
	//
	// Here a contract the transaction imports tries to borrow the contract that
	// the same transaction is adding.
	// The attempt must fail with a clear error,
	// not find the contract and not crash.

	// The compiled VM runs the initializer with its own context (see the TODO
	// in vmEnvironment.LoadContractValue), so it shares nothing to leak and this
	// exercises only the interpreter.
	if *compile {
		t.Skip("interpreter-only; the VM does not yet share the deploying context")
	}

	runtime := NewTestRuntime()

	user := common.MustBytesToAddress([]byte{0x1})
	deployer := common.MustBytesToAddress([]byte{0x2})

	accountCodes := map[common.Location][]byte{}
	var signers []common.Address

	runtimeInterface := &TestRuntimeInterface{
		OnGetCode: func(location Location) ([]byte, error) {
			return accountCodes[location], nil
		},
		Storage: NewTestLedger(nil, nil),
		OnGetSigningAccounts: func() ([]Address, error) {
			return signers, nil
		},
		OnResolveLocation: NewSingleIdentifierLocationResolver(t),
		OnGetAccountContractCode: func(location common.AddressLocation) ([]byte, error) {
			return accountCodes[location], nil
		},
		OnUpdateAccountContractCode: func(location common.AddressLocation, code []byte) error {
			accountCodes[location] = code
			return nil
		},
		OnEmitEvent: func(_ cadence.Event) error { return nil },
	}

	nextTransactionLocation := NewTransactionLocationGenerator()

	execute := func(source string, ss ...common.Address) error {
		signers = ss
		runtimeInterface.Programs = nil
		return runtime.ExecuteTransaction(
			Script{
				Source: []byte(source),
			},
			Context{
				Interface: runtimeInterface,
				Location:  nextTransactionLocation(),
				UseVM:     *compile,
			},
		)
	}

	// 0x1 holds a contract interface and a helper contract. The helper borrows
	// the contract named "C" from a given account.
	const interfaceContract = `
      access(all) contract interface Greeting {
          access(all) fun hello(): String
      }
    `
	err := execute(
		string(DeploymentTransaction("Greeting", []byte(interfaceContract))),
		user,
	)
	require.NoError(t, err)

	const helperContract = `
      import Greeting from 0x1

      access(all) contract Helper {
          access(all) fun borrows(_ address: Address): Bool {
              return getAccount(address).contracts.borrow<&{Greeting}>(name: "C") != nil
          }
      }
    `
	err = execute(
		string(DeploymentTransaction("Helper", []byte(helperContract))),
		user,
	)
	require.NoError(t, err)

	// 0x2 adds contract "C" and, in the same transaction, asks the helper to
	// borrow it.
	const addedContract = `
      import Greeting from 0x1

      access(all) contract C: Greeting {
          access(all) fun hello(): String { return "hi" }
      }
    `
	deploy := fmt.Sprintf(`
      import Helper from 0x1

      transaction {
          prepare(signer: auth(Contracts) &Account) {
              signer.contracts.add(name: "C", code: "%s".decodeHex())
              Helper.borrows(0x2)
          }
      }
    `, hex.EncodeToString([]byte(addedContract)))

	err = execute(deploy, deployer)
	RequireError(t, err)
	require.ErrorContains(t, err, "failed to load contract")
}

func TestRuntimeContractDeploymentInitializerFailureUnregistersSubInterpreter(t *testing.T) {
	skipContractDeploymentOnVM(t)

	t.Parallel()

	contractLocation := common.AddressLocation{
		Address: common.MustBytesToAddress([]byte{0x1}),
		Name:    "Test",
	}
	contract := []byte(`
      access(all) contract Test {
          init(_ succeeds: Bool) {
              assert(succeeds, message: "initializer aborted")
          }
      }
    `)
	transaction := fmt.Appendf(nil, `
      transaction {
          prepare(signer: auth(AddContract) &Account) {
              let code = "%x".decodeHex()
              expectInitializerFailure(fun () {
                  signer.contracts.add(name: "Test", code: code, false)
              })
              signer.contracts.add(name: "Test", code: code, true)
          }
      }
    `, contract)

	var accountCode []byte
	runtimeInterface := &TestRuntimeInterface{
		Storage: NewTestLedger(nil, nil),
		OnGetSigningAccounts: func() ([]Address, error) {
			return []Address{contractLocation.Address}, nil
		},
		OnGetAccountContractCode: func(_ common.AddressLocation) ([]byte, error) {
			return accountCode, nil
		},
		OnUpdateAccountContractCode: func(location common.AddressLocation, code []byte) error {
			assert.Equal(t, contractLocation, location)
			accountCode = code
			return nil
		},
		OnEmitEvent: func(_ cadence.Event) error { return nil },
	}

	environment := newTransactionEnvironment()
	callbackType := &sema.FunctionType{ReturnTypeAnnotation: sema.VoidTypeAnnotation}
	environment.DeclareValue(
		stdlib.NewInterpreterStandardLibraryStaticFunction(
			"expectInitializerFailure",
			&sema.FunctionType{
				Parameters: []sema.Parameter{
					{
						Label:          sema.ArgumentLabelNotRequired,
						Identifier:     "deploy",
						TypeAnnotation: sema.NewTypeAnnotation(callbackType),
					},
				},
				ReturnTypeAnnotation: sema.VoidTypeAnnotation,
			},
			"",
			func(
				context interpreter.NativeFunctionContext,
				_ interpreter.TypeArgumentsIterator,
				_ interpreter.ArgumentTypesIterator,
				_ interpreter.Value,
				args []interpreter.Value,
			) interpreter.Value {
				// Catch the initializer error in Go
				// so the same transaction can retry the deployment.
				inter := context.(*interpreter.Interpreter)
				deploy := args[0].(interpreter.FunctionValue)
				_, err := interpreter.InvokeFunctionValue(inter, deploy, nil, nil, nil, sema.VoidType)
				var assertionError *stdlib.AssertionError
				require.ErrorAs(t, err, &assertionError)
				assert.Equal(t, "initializer aborted", assertionError.Message)
				assert.Equal(t, contractLocation, assertionError.Location)
				assert.Nil(t, inter.LoadedSubInterpreter(contractLocation), "failed deployment left a registered sub-interpreter")
				assert.Empty(t, accountCode)
				return interpreter.Void
			},
		),
		nil,
	)

	runtime := NewTestRuntime()
	err := runtime.ExecuteTransaction(
		Script{Source: transaction},
		Context{
			Interface:   runtimeInterface,
			Environment: environment,
			Location:    NewTransactionLocationGenerator()(),
			UseVM:       *compile,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, contract, accountCode)
}

func TestRuntimeContractDeploymentNotSupportedOnVM(t *testing.T) {

	t.Parallel()

	// The compiled VM runs a contract initializer in a child VM that shares the
	// deploying VM's context (vm.NewChildVM), which is not implemented yet.
	// Until it is, deploying a contract on the VM must fail with a clear error
	// rather than run the initializer with its own, unshared context.
	//
	// This forces the VM regardless of the -compile flag.

	runtime := NewTestRuntime()

	deployer := common.MustBytesToAddress([]byte{0x1})

	accountCodes := map[common.Location][]byte{}
	var signers []common.Address

	runtimeInterface := &TestRuntimeInterface{
		OnGetCode: func(location Location) ([]byte, error) {
			return accountCodes[location], nil
		},
		Storage: NewTestLedger(nil, nil),
		OnGetSigningAccounts: func() ([]Address, error) {
			return signers, nil
		},
		OnResolveLocation: NewSingleIdentifierLocationResolver(t),
		OnGetAccountContractCode: func(location common.AddressLocation) ([]byte, error) {
			return accountCodes[location], nil
		},
		OnUpdateAccountContractCode: func(location common.AddressLocation, code []byte) error {
			accountCodes[location] = code
			return nil
		},
		OnEmitEvent: func(_ cadence.Event) error { return nil },
	}

	const contract = `access(all) contract Test {}`

	signers = []common.Address{deployer}
	err := runtime.ExecuteTransaction(
		Script{
			Source: DeploymentTransaction("Test", []byte(contract)),
		},
		Context{
			Interface: runtimeInterface,
			Location:  NewTransactionLocationGenerator()(),
			UseVM:     true,
		},
	)
	RequireError(t, err)
	require.ErrorContains(t, err, "NewChildVM is not implemented yet")
}

func TestRuntimeContractDeploymentInitializerReferenceUseAfterMove(t *testing.T) {

	t.Parallel()

	skipContractDeploymentOnVM(t)

	// A contract initializer hands a reference-producing closure back to the
	// deploying transaction through a callback.
	// A reference the transaction obtains through that closure
	// must be invalidated when the transaction moves the referenced resource,
	// so the resource cannot be used again after the move.
	//
	// This is the core of a value-duplication attack, reduced to the gist:
	// the holder's inner vault is moved out while the holder stays alive
	// (as a deposit that keeps the deposited resource would),
	// then the smuggled reference withdraws from the moved vault again.
	// That second use must abort.

	runtime := NewTestRuntime()

	address := common.MustBytesToAddress([]byte{0x1})

	accountCodes := map[common.Location][]byte{}
	var signers []common.Address

	runtimeInterface := &TestRuntimeInterface{
		OnGetCode: func(location Location) ([]byte, error) {
			return accountCodes[location], nil
		},
		Storage: NewTestLedger(nil, nil),
		OnGetSigningAccounts: func() ([]Address, error) {
			return signers, nil
		},
		OnResolveLocation: NewSingleIdentifierLocationResolver(t),
		OnGetAccountContractCode: func(location common.AddressLocation) ([]byte, error) {
			return accountCodes[location], nil
		},
		OnUpdateAccountContractCode: func(location common.AddressLocation, code []byte) error {
			accountCodes[location] = code
			return nil
		},
		OnEmitEvent: func(_ cadence.Event) error { return nil },
	}

	nextTransactionLocation := NewTransactionLocationGenerator()

	execute := func(source string, ss ...common.Address) error {
		signers = ss
		runtimeInterface.Programs = nil
		return runtime.ExecuteTransaction(
			Script{
				Source: []byte(source),
			},
			Context{
				Interface: runtimeInterface,
				Location:  nextTransactionLocation(),
				UseVM:     *compile,
			},
		)
	}

	// A holder keeps its inner vault alive after the vault is moved out:
	// take() swaps in a fresh empty vault and returns the original.
	const holderContract = `
      access(all) contract VaultHolder {

          access(all) resource Vault {
              access(all) var balance: Int
              init(balance: Int) { self.balance = balance }
              access(all) fun withdraw(amount: Int): @Vault {
                  self.balance = self.balance - amount
                  return <- create Vault(balance: amount)
              }
          }

          access(all) resource Holder {
              access(all) var vault: @Vault
              init(vault: @Vault) { self.vault <- vault }
              access(all) fun take(): @Vault {
                  let taken <- self.vault <- create Vault(balance: 0)
                  return <- taken
              }
          }

          access(all) fun makeVault(balance: Int): @Vault {
              return <- create Vault(balance: balance)
          }

          access(all) fun makeHolder(_ vault: @Vault): @Holder {
              return <- create Holder(vault: <- vault)
          }
      }
    `
	err := execute(
		string(DeploymentTransaction("VaultHolder", []byte(holderContract))),
		address,
	)
	require.NoError(t, err)

	// The initializer passes back a closure that returns a reference to the
	// holder's inner vault. That reference is created where the closure runs,
	// in the initializer.
	const smugglerContract = `
      import VaultHolder from 0x1

      access(all) contract Smuggler {
          init(receiver: fun(fun(&VaultHolder.Holder): &VaultHolder.Vault): Void) {
              receiver(fun (holder: &VaultHolder.Holder): &VaultHolder.Vault {
                  return holder.vault
              })
          }
      }
    `

	deploy := fmt.Sprintf(`
      import VaultHolder from 0x1

      transaction {
          prepare(signer: auth(Contracts) &Account) {
              var smuggled: [fun(&VaultHolder.Holder): &VaultHolder.Vault] = []
              signer.contracts.add(
                  name: "Smuggler",
                  code: "%s".decodeHex(),
                  fun (f: fun(&VaultHolder.Holder): &VaultHolder.Vault) {
                      smuggled.append(f)
                  }
              )

              let holder <- VaultHolder.makeHolder(<- VaultHolder.makeVault(balance: 100))

              // Reference to the inner vault, created in the initializer.
              let zombie = smuggled[0](&holder as &VaultHolder.Holder)

              // Move the vault out of the holder; the holder stays alive.
              let moved <- holder.take()

              // Use-after-move: the reference points at the moved vault.
              // It must be invalid now, so this withdraw aborts.
              let stolen <- zombie.withdraw(amount: 100)

              destroy stolen
              destroy moved
              destroy holder
          }
      }
    `, hex.EncodeToString([]byte(smugglerContract)))

	err = execute(deploy, address)
	RequireError(t, err)
	require.ErrorContains(t, err, "has been moved or destroyed")
}

func TestRuntimeContractDeploymentInitializerDestroyInvalidation(t *testing.T) {

	t.Parallel()

	skipContractDeploymentOnVM(t)

	// The mirror of TestRuntimeContractDeploymentInitializerReferenceInvalidation:
	// the reference is created in the deploying transaction,
	// and the referenced resource is destroyed
	// by code that runs in the contract initializer.
	//
	// The transaction creates a resource in an array,
	// takes a reference to that element,
	// and hands an authorized reference to the array to the initializer.
	// The initializer removes the element and destroys it.
	// The transaction then reads its reference again.
	// The read must abort.

	runtime := NewTestRuntime()

	address := common.MustBytesToAddress([]byte{0x1})

	accountCodes := map[common.Location][]byte{}
	var signers []common.Address

	runtimeInterface := &TestRuntimeInterface{
		OnGetCode: func(location Location) ([]byte, error) {
			return accountCodes[location], nil
		},
		Storage: NewTestLedger(nil, nil),
		OnGetSigningAccounts: func() ([]Address, error) {
			return signers, nil
		},
		OnResolveLocation: NewSingleIdentifierLocationResolver(t),
		OnGetAccountContractCode: func(location common.AddressLocation) ([]byte, error) {
			return accountCodes[location], nil
		},
		OnUpdateAccountContractCode: func(location common.AddressLocation, code []byte) error {
			accountCodes[location] = code
			return nil
		},
		OnEmitEvent:  func(_ cadence.Event) error { return nil },
		OnProgramLog: func(_ string) {},
	}

	nextTransactionLocation := NewTransactionLocationGenerator()

	execute := func(source string, ss ...common.Address) error {
		signers = ss
		runtimeInterface.Programs = nil
		return runtime.ExecuteTransaction(
			Script{
				Source: []byte(source),
			},
			Context{
				Interface: runtimeInterface,
				Location:  nextTransactionLocation(),
				UseVM:     *compile,
			},
		)
	}

	const libraryContract = `
      access(all) contract Lib {
          access(all) resource R {
              access(all) var n: Int
              init() { self.n = 42 }
          }
          access(all) fun make(): @R {
              return <- create R()
          }
      }
    `
	err := execute(
		string(DeploymentTransaction("Lib", []byte(libraryContract))),
		address,
	)
	require.NoError(t, err)

	const destroyerContract = `
      import Lib from 0x1

      access(all) contract Destroyer {
          init(array: auth(Mutate) &[Lib.R]) {
              destroy array.remove(at: 0)
          }
      }
    `

	deploy := fmt.Sprintf(`
      import Lib from 0x1

      transaction {
          prepare(signer: auth(Contracts) &Account) {
              let array: @[Lib.R] <- [<- Lib.make()]
              let arrayRef = &array as auth(Mutate) &[Lib.R]

              // Created in the transaction.
              let ref = &array[0] as &Lib.R
              log(ref.n)

              // Destroyed by code running in the initializer.
              signer.contracts.add(
                  name: "Destroyer",
                  code: "%s".decodeHex(),
                  arrayRef
              )

              // Must abort: the reference was invalidated by the destroy.
              log(ref.n)

              destroy array
          }
      }
    `, hex.EncodeToString([]byte(destroyerContract)))

	err = execute(deploy, address)
	RequireError(t, err)
	require.ErrorContains(t, err, "has been moved or destroyed")
}
