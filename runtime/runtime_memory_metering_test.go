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
	"fmt"
	"math/big"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onflow/cadence"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/encoding/json"
	"github.com/onflow/cadence/errors"
	"github.com/onflow/cadence/interpreter"
	. "github.com/onflow/cadence/runtime"
	. "github.com/onflow/cadence/test_utils/common_utils"
	. "github.com/onflow/cadence/test_utils/runtime_utils"
)

type testMemoryGauge struct {
	meter map[common.MemoryKind]uint64
}

func newTestMemoryGauge() *testMemoryGauge {
	return &testMemoryGauge{
		meter: make(map[common.MemoryKind]uint64),
	}
}

func (g *testMemoryGauge) MeterMemory(usage common.MemoryUsage) error {
	g.meter[usage.Kind] += usage.Amount
	return nil
}

func (g *testMemoryGauge) getMemory(kind common.MemoryKind) uint64 {
	return g.meter[kind]
}

func TestRuntimeInterpreterAddressLocationMetering(t *testing.T) {

	t.Parallel()

	t.Run("add contract", func(t *testing.T) {
		t.Parallel()

		script := `
		access(all) struct S {}

		access(all) fun main() {
			let s = CompositeType("A.0000000000000001.S")
		}
        `

		memoryGauge := newTestMemoryGauge()

		var accountCode []byte
		runtimeInterface := &TestRuntimeInterface{
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{{42}}, nil
			},
			Storage: NewTestLedger(nil, nil),
			OnGetAccountContractCode: func(_ common.AddressLocation) (code []byte, err error) {
				return accountCode, nil
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindAddressLocation))
		assert.Equal(t, uint64(2), memoryGauge.getMemory(common.MemoryKindElaboration))
		assert.Equal(t, uint64(0), memoryGauge.getMemory(common.MemoryKindRawString))
		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})
}

func TestRuntimeInterpreterElaborationImportMetering(t *testing.T) {
	skipContractDeploymentOnVM(t)

	t.Parallel()

	contracts := [...][]byte{
		[]byte(`access(all) contract C0 {}`),
		[]byte(`access(all) contract C1 {}`),
		[]byte(`access(all) contract C2 {}`),
		[]byte(`access(all) contract C3 {}`),
	}

	importExpressions := [len(contracts)]string{}
	for i := range contracts {
		importExpressions[i] = fmt.Sprintf("import C%d from 0x1\n", i)
	}

	addressValue := cadence.BytesToAddress([]byte{byte(1)})

	test := func(imports int) {
		t.Run(fmt.Sprintf("import %d", imports), func(t *testing.T) {

			t.Parallel()

			script := "access(all) fun main() {}"
			for j := 0; j <= imports; j++ {
				script = importExpressions[j] + script
			}

			runtime := NewTestRuntime()

			memoryGauge := newTestMemoryGauge()

			accountCodes := map[common.Location][]byte{}

			runtimeInterface := &TestRuntimeInterface{
				OnGetCode: func(location Location) (bytes []byte, err error) {
					return accountCodes[location], nil
				},
				Storage: NewTestLedger(nil, nil),
				OnGetSigningAccounts: func() ([]Address, error) {
					return []Address{Address(addressValue)}, nil
				},
				OnResolveLocation: NewSingleIdentifierLocationResolver(t),
				OnUpdateAccountContractCode: func(location common.AddressLocation, code []byte) error {
					accountCodes[location] = code
					return nil
				},
				OnGetAccountContractCode: func(location common.AddressLocation) (code []byte, err error) {
					code = accountCodes[location]
					return code, nil
				},
				OnEmitEvent: func(_ cadence.Event) error {
					return nil
				},
			}

			nextTransactionLocation := NewTransactionLocationGenerator()

			for j := 0; j <= imports; j++ {
				err := runtime.ExecuteTransaction(
					Script{
						Source: DeploymentTransaction(fmt.Sprintf("C%d", j), contracts[j]),
					},
					Context{
						Interface:   runtimeInterface,
						Location:    nextTransactionLocation(),
						MemoryGauge: memoryGauge,
						UseVM:       *compile,
					},
				)
				require.NoError(t, err)
				// one for each deployment transaction and one for each contract
				assert.Equal(t, uint64(2*j+2), memoryGauge.getMemory(common.MemoryKindElaboration))

				assert.Equal(t, uint64(1+j), memoryGauge.getMemory(common.MemoryKindCadenceAddressValue))
			}

			_, err := runtime.ExecuteScript(
				Script{
					Source: []byte(script),
				},
				Context{
					Interface:   runtimeInterface,
					Location:    common.ScriptLocation{},
					MemoryGauge: memoryGauge,
					UseVM:       *compile,
				},
			)
			require.NoError(t, err)

			// in addition to the elaborations metered above, we also meter
			// one more for the script and one more for each contract imported
			assert.Equal(t, uint64(3*imports+4), memoryGauge.getMemory(common.MemoryKindElaboration))
		})
	}

	for imports := range contracts {
		test(imports)
	}
}

func TestRuntimeCadenceValueAndTypeMetering(t *testing.T) {

	t.Parallel()

	t.Run("import type Int small value", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					cadence.NewInt(12),
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("import type Int large value", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		largeBigInt := &big.Int{}
		largeBigInt.Exp(big.NewInt(2<<33), big.NewInt(6), nil)
		largeInt := cadence.NewInt(0)
		largeInt.Value = largeBigInt

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					largeInt,
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("import type Int8", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int8) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					cadence.NewInt8(12),
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("import type Int16", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int16) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					cadence.NewInt16(12),
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("import type Int32", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int32) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					cadence.NewInt32(12),
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("import type Int64", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int64) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					cadence.NewInt64(12),
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("import type Int128", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int128) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					cadence.NewInt128(12),
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("import type Int256", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(a: Int256) {
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
				Arguments: encodeArgs([]cadence.Value{
					cadence.NewInt256(12),
				}),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceVoidValue))
	})

	t.Run("return value Int small value", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int {
				let a = Int(2)
				return a
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(8), memoryGauge.getMemory(common.MemoryKindCadenceIntValue))
	})

	t.Run("return value Int large value", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int {
				let a = Int(1)
				let b = a << 64
				return b
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(16), memoryGauge.getMemory(common.MemoryKindCadenceIntValue))
	})

	t.Run("return value Int8", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int8 {
                return 12
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(1), memoryGauge.getMemory(common.MemoryKindCadenceNumberValue))
	})

	t.Run("return value Int16", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int16 {
                return 12
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(2), memoryGauge.getMemory(common.MemoryKindCadenceNumberValue))
	})

	t.Run("return value Int32", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int32 {
                return 12
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(4), memoryGauge.getMemory(common.MemoryKindCadenceNumberValue))
	})

	t.Run("return value Int64", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int64 {
                return 12
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(8), memoryGauge.getMemory(common.MemoryKindCadenceNumberValue))
	})

	t.Run("return value Int128", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int128 {
                return 12
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(16), memoryGauge.getMemory(common.MemoryKindCadenceNumberValue))
	})

	t.Run("return value Int256", func(t *testing.T) {
		t.Parallel()

		script := `
            access(all) fun main(): Int256 {
                return 12
            }
        `

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t, uint64(32), memoryGauge.getMemory(common.MemoryKindCadenceNumberValue))
	})
}

func TestRuntimeLogFunctionStringConversionMetering(t *testing.T) {

	t.Parallel()

	testMetering := func(strLiteral string) (meteredAmount, actualLen uint64) {

		script := fmt.Sprintf(
			`
                access(all) fun main() {
                    let s = "%s"
                    log(s)
                }
            `,
			strLiteral,
		)

		var loggedString string
		var accountCode []byte

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{{42}}, nil
			},
			Storage: NewTestLedger(nil, nil),
			OnGetAccountContractCode: func(location common.AddressLocation) (code []byte, err error) {
				return accountCode, nil
			},
			OnProgramLog: func(s string) {
				loggedString = s
			},
		}

		runtime := NewTestRuntime()

		_, err := runtime.ExecuteScript(
			Script{
				Source: []byte(script),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		return memoryGauge.getMemory(common.MemoryKindRawString), uint64(len(loggedString))
	}

	emptyStrMeteredAmount, emptyStrActualLen := testMetering("")
	nonEmptyStrMeteredAmount, nonEmptyStrActualLen := testMetering("Hello, World!")

	// Compare the diffs, to eliminate the other raw-strings metered (a.g: as part of AST)
	diffOfActualLen := nonEmptyStrActualLen - emptyStrActualLen
	diffOfMeteredAmount := nonEmptyStrMeteredAmount - emptyStrMeteredAmount

	assert.Equal(t, diffOfActualLen, diffOfMeteredAmount)
}

func TestRuntimeStorageCommitsMetering(t *testing.T) {

	t.Parallel()

	t.Run("storage used empty", func(t *testing.T) {
		t.Parallel()

		code := []byte(`
            transaction {
                prepare(signer: &Account) {
                    signer.storage.used
                }
            }
        `)

		memoryGauge := newTestMemoryGauge()

		storageUsedInvoked := false

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{{42}}, nil
			},
			OnGetStorageUsed: func(_ interpreter.InvocationContext, _ Address) (uint64, error) {
				// Before the storageUsed function is invoked, the deltas must have been committed.
				// So the encoded slabs must have been metered at this point.
				assert.Equal(t, uint64(0), memoryGauge.getMemory(common.MemoryKindAtreeEncodedSlab))

				storageUsedInvoked = true

				return 1, nil
			},
		}

		runtime := NewTestRuntime()

		err := runtime.ExecuteTransaction(
			Script{
				Source: code,
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.TransactionLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)

		require.NoError(t, err)
		assert.True(t, storageUsedInvoked)
		assert.Equal(t, uint64(0), memoryGauge.getMemory(common.MemoryKindAtreeEncodedSlab))
	})

	t.Run("account.storage.save", func(t *testing.T) {
		t.Parallel()

		code := []byte(`
            transaction {
                prepare(signer: auth(Storage) &Account) {
                    signer.storage.save([[1, 2, 3], [4, 5, 6]], to: /storage/test)
                }
            }
        `)

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{{42}}, nil
			},
		}

		runtime := NewTestRuntime()

		err := runtime.ExecuteTransaction(
			Script{
				Source: code,
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.TransactionLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t,
			uint64(5),
			memoryGauge.getMemory(common.MemoryKindAtreeEncodedSlab),
		)
	})

	t.Run("storage used non empty", func(t *testing.T) {
		t.Parallel()

		code := []byte(`
            transaction {
                prepare(signer: auth(Storage) &Account) {
                    signer.storage.save([[1, 2, 3], [4, 5, 6]], to: /storage/test)
                    signer.storage.used
                }
            }
        `)

		memoryGauge := newTestMemoryGauge()

		storageUsedInvoked := false

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{{42}}, nil
			},
			OnGetStorageUsed: func(_ interpreter.InvocationContext, _ Address) (uint64, error) {
				// Before the storageUsed function is invoked, the deltas must have been committed.
				// So the encoded slabs must have been metered at this point.
				assert.Equal(t,
					uint64(5),
					memoryGauge.getMemory(common.MemoryKindAtreeEncodedSlab),
				)

				storageUsedInvoked = true

				return 1, nil
			},
		}

		runtime := NewTestRuntime()

		err := runtime.ExecuteTransaction(
			Script{
				Source: code,
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.TransactionLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)
		assert.True(t, storageUsedInvoked)

		assert.Equal(t,
			uint64(5),
			memoryGauge.getMemory(common.MemoryKindAtreeEncodedSlab),
		)
	})
}

type testMemoryError struct{}

var _ errors.UserError = testMemoryError{}

func (testMemoryError) IsUserError() {}

func (testMemoryError) Error() string {
	return "memory limit exceeded"
}

func TestRuntimeMemoryMeteringErrors(t *testing.T) {

	t.Parallel()

	runtime := NewTestRuntime()

	executeScript := func(script []byte, args ...cadence.Value) error {

		nextScriptLocation := NewScriptLocationGenerator()

		runtimeInterface := &TestRuntimeInterface{
			OnDecodeArgument: func(b []byte, t cadence.Type) (value cadence.Value, err error) {
				return json.Decode(nil, b)
			},
		}

		memoryGauge := common.FunctionMemoryGauge(
			func(usage common.MemoryUsage) error {
				if usage.Kind == common.MemoryKindStringValue ||
					usage.Kind == common.MemoryKindArrayValueBase ||
					usage.Kind == common.MemoryKindErrorToken {

					return testMemoryError{}
				}
				return nil
			},
		)

		_, err := runtime.ExecuteScript(
			Script{
				Source:    script,
				Arguments: encodeArgs(args),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    nextScriptLocation(),
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)

		return err
	}

	t.Run("no errors", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
            access(all) fun main() {}
        `)

		err := executeScript(script)
		assert.NoError(t, err)
	})

	t.Run("importing", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
            access(all) fun main(x: String) {}
        `)

		err := executeScript(
			script,
			cadence.String("hello"),
		)
		RequireError(t, err)

		assert.ErrorIs(t, err, testMemoryError{})
	})

	t.Run("at lexer", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
            access(all) fun main() {
                0b
            }
        `)

		err := executeScript(script)

		require.IsType(t, Error{}, err)
		runtimeError := err.(Error)

		require.IsType(t, errors.MemoryMeteringError{}, runtimeError.Err)
		fatalError := runtimeError.Err.(errors.MemoryMeteringError)

		assert.Contains(t, fatalError.Error(), "memory limit exceeded")
	})

	t.Run("at interpreter", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
            access(all) fun main() {
                let x: [AnyStruct] = []
            }
        `)

		err := executeScript(script)
		RequireError(t, err)

		assert.ErrorIs(t, err, testMemoryError{})
	})

	t.Run("regular error returned", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
            access(all) fun foo() {}

            access(all) fun main() {
                foo()
            }
        `)

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
		}

		memoryGauge := common.FunctionMemoryGauge(
			func(_ common.MemoryUsage) error {
				return fmt.Errorf("memory limit exceeded")
			},
		)

		nextScriptLocation := NewScriptLocationGenerator()

		_, err := runtime.ExecuteScript(
			Script{
				Source: script,
			},
			Context{
				Interface:   runtimeInterface,
				Location:    nextScriptLocation(),
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)

		require.Error(t, err)

		var meteringErr errors.MemoryMeteringError
		require.ErrorAs(t, err, &meteringErr)
	})

	t.Run("regular error panicked", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
	       access(all) fun foo() {}

	       access(all) fun main() {
	           foo()
	       }
	   `)

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
		}

		memoryGauge := common.FunctionMemoryGauge(
			func(_ common.MemoryUsage) error {
				panic(fmt.Errorf("memory limit exceeded"))
			},
		)

		nextScriptLocation := NewScriptLocationGenerator()

		_, err := runtime.ExecuteScript(
			Script{
				Source: script,
			},
			Context{
				Interface:   runtimeInterface,
				Location:    nextScriptLocation(),
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)

		require.Error(t, err)
	})

	t.Run("go runtime error panicked", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
	       access(all) fun foo() {}

	       access(all) fun main() {
	           foo()
	       }
	   `)

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
		}

		memoryGauge := common.FunctionMemoryGauge(
			func(_ common.MemoryUsage) error {
				// Cause a runtime error
				var x any = "hello"
				_ = x.(int)
				return nil
			},
		)

		nextScriptLocation := NewScriptLocationGenerator()

		_, err := runtime.ExecuteScript(
			Script{
				Source: script,
			},
			Context{
				Interface:   runtimeInterface,
				Location:    nextScriptLocation(),
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)

		require.Error(t, err)
	})

	t.Run("go runtime error returned", func(t *testing.T) {
		t.Parallel()

		script := []byte(`
            access(all) event Foo()

            access(all) fun main() {
                emit Foo()
            }
        `)

		runtimeInterface := &TestRuntimeInterface{
			Storage: NewTestLedger(nil, nil),
		}

		memoryGauge := common.FunctionMemoryGauge(
			func(_ common.MemoryUsage) (err error) {
				// Cause a runtime error. Catch it and return.
				var x any = "hello"
				defer func() {
					if r := recover(); r != nil {
						if r, ok := r.(error); ok {
							err = r
						}
					}
				}()

				_ = x.(int)

				return
			},
		)

		nextScriptLocation := NewScriptLocationGenerator()

		_, err := runtime.ExecuteScript(
			Script{
				Source: script,
			},
			Context{
				Interface:   runtimeInterface,
				Location:    nextScriptLocation(),
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)

		require.Error(t, err)
	})
}

func TestRuntimeMeterEncoding(t *testing.T) {

	t.Parallel()

	t.Run("string", func(t *testing.T) {

		t.Parallel()

		config := DefaultTestInterpreterConfig
		config.AtreeValidationEnabled = false
		rt := NewTestRuntimeWithConfig(config)

		address := common.MustBytesToAddress([]byte{0x1})
		storage := NewTestLedger(nil, nil)

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			Storage: storage,
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{address}, nil
			},
		}

		text := "A quick brown fox jumps over the lazy dog"

		err := rt.ExecuteTransaction(
			Script{
				Source: fmt.Appendf(nil,
					`
                      transaction() {
                          prepare(acc: auth(Storage) &Account) {
                              var s = "%s"
                              acc.storage.save(s, to:/storage/some_path)
                          }
                      }
                    `,
					text,
				),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.TransactionLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t,
			uint64(107),
			memoryGauge.getMemory(common.MemoryKindBytes),
		)
	})

	t.Run("string in loop", func(t *testing.T) {

		t.Parallel()

		config := DefaultTestInterpreterConfig
		config.AtreeValidationEnabled = false
		rt := NewTestRuntimeWithConfig(config)

		address := common.MustBytesToAddress([]byte{0x1})
		storage := NewTestLedger(nil, nil)

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			Storage: storage,
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{address}, nil
			},
		}

		text := "A quick brown fox jumps over the lazy dog"

		err := rt.ExecuteTransaction(
			Script{
				Source: fmt.Appendf(nil,
					`
                      transaction() {
                          prepare(acc: auth(Storage) &Account) {
                              var i = 0
                              var s = "%s"
                              while i<1000 {
                                  let path = StoragePath(identifier: "i".concat(i.toString()))!
                                  acc.storage.save(s, to: path)
                                  i=i+1
                              }
                          }
                      }
                    `,
					text,
				),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.TransactionLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		assert.Equal(t,
			uint64(61494),
			memoryGauge.getMemory(common.MemoryKindBytes),
		)
	})

	t.Run("composite", func(t *testing.T) {

		t.Parallel()

		config := DefaultTestInterpreterConfig
		config.AtreeValidationEnabled = false
		rt := NewTestRuntimeWithConfig(config)

		address := common.MustBytesToAddress([]byte{0x1})
		storage := NewTestLedger(nil, nil)

		memoryGauge := newTestMemoryGauge()

		runtimeInterface := &TestRuntimeInterface{
			Storage: storage,
			OnGetSigningAccounts: func() ([]Address, error) {
				return []Address{address}, nil
			},
		}

		_, err := rt.ExecuteScript(
			Script{
				Source: []byte(`
                  access(all) fun main() {
                      let acc = getAuthAccount<auth(Storage) &Account>(0x02)
                      var i = 0
                      var f = Foo()
                      while i<1000 {
                          let path = StoragePath(identifier: "i".concat(i.toString()))!
                          acc.storage.save(f, to: path)
                          i=i+1
                      }
                  }

                  access(all) struct Foo {
                      access(self) var id: Int
                      init() {
                          self.id = 123456789
                      }
                  }
                `),
			},
			Context{
				Interface:   runtimeInterface,
				Location:    common.ScriptLocation{},
				MemoryGauge: memoryGauge,
				UseVM:       *compile,
			},
		)
		require.NoError(t, err)

		// Scripts should not perform any encoding
		assert.Equal(t,
			uint64(0),
			memoryGauge.getMemory(common.MemoryKindBytes),
		)
	})
}
