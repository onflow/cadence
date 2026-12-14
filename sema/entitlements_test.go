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

package sema_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onflow/cadence/ast"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/sema"
	. "github.com/onflow/cadence/test_utils/sema_utils"
)

func TestCheckBasicEntitlementDeclaration(t *testing.T) {

	t.Parallel()

	t.Run("basic", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheck(t, `
            entitlement E
        `)

		assert.NoError(t, err)
		entitlement := checker.Elaboration.EntitlementType("S.test.E")
		assert.Equal(t, "E", entitlement.String())
	})

	t.Run("access(self) access", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(self) entitlement E
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessModifierError{}, errs[0])
	})
}

func TestCheckBasicEntitlementMappingDeclaration(t *testing.T) {

	t.Parallel()

	t.Run("basic", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheck(t, `
            entitlement mapping M {}
        `)

		assert.NoError(t, err)
		entitlement := checker.Elaboration.EntitlementMapType("S.test.M")
		assert.Equal(t, "M", entitlement.String())
	})

	t.Run("with mappings", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheck(t, `
            entitlement A

            entitlement B

            entitlement C

            entitlement mapping M {
                A -> B
                B -> C
            }
        `)

		assert.NoError(t, err)
		entitlement := checker.Elaboration.EntitlementMapType("S.test.M")
		assert.Equal(t, "M", entitlement.String())
		assert.Equal(t, 2, len(entitlement.Relations))
	})

	t.Run("access(self) access", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(self) entitlement mapping M {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessModifierError{}, errs[0])
	})
}

func TestCheckBasicEntitlementMappingNonEntitlements(t *testing.T) {

	t.Parallel()

	t.Run("resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A

            resource B {}

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("struct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A

            struct B {}

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("attachment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A

            attachment B for AnyStruct {}

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A

            resource interface B {}

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("contract", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement B

            contract A {}

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("event", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement B

            event A()

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("enum", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement B

            enum A: UInt8 {}

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("simple type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement B

            entitlement mapping M {
                Int -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[0])
	})

	t.Run("other mapping", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement B

            entitlement mapping A {}

            entitlement mapping M {
                A -> B
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[0])
	})
}

func TestCheckEntitlementDeclarationNesting(t *testing.T) {
	t.Parallel()

	t.Run("in contract", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract C {
                entitlement E
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("in contract interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract interface C {
                entitlement E
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("in resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource R {
                entitlement E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in resource interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource interface R {
                entitlement E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in attachment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            attachment A for AnyStruct {
                entitlement E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in struct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                entitlement E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in struct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct interface S {
                entitlement E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in enum", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            enum X: UInt8 {
                entitlement E
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEnumCaseError{}, errs[1])
	})
}

func TestCheckEntitlementMappingDeclarationNesting(t *testing.T) {
	t.Parallel()

	t.Run("in contract", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract C {
                entitlement mapping M {}
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("in contract interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract interface C {
                entitlement mapping M {}
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("in resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource R {
                entitlement mapping M {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in resource interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource interface R {
                entitlement mapping M {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in attachment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            attachment A for AnyStruct {
                entitlement mapping M {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in struct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                entitlement mapping M {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in struct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct interface S {
                entitlement mapping M {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
	})

	t.Run("in enum", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            enum X: UInt8 {
                entitlement mapping M {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEnumCaseError{}, errs[1])
	})
}

func TestCheckBasicEntitlementAccess(t *testing.T) {

	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface S {
                access(E) let foo: String
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("multiple entitlements conjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A

            entitlement B

            entitlement C

            resource interface R {
                access(A, B) let foo: String
                access(B, C) fun bar()
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("multiple entitlements disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A

            entitlement B

            entitlement C

            resource interface R {
                access(A | B) let foo: String
                access(B | C) fun bar()
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("valid in contract", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract C {
                entitlement E

                struct interface S {
                    access(E) let foo: String
                }
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("valid in contract interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract interface C {
                entitlement E

                struct interface S {
                    access(E) let foo: String
                }
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("qualified", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract C {

                entitlement E

                struct interface S {
                    access(E) let foo: String
                }
            }

            resource R {
                access(C.E) fun bar() {}
            }
        `)

		assert.NoError(t, err)
	})
}

func TestCheckInvalidEntitlementAccess(t *testing.T) {

	t.Parallel()

	t.Run("invalid variable decl", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            access(E) var x: String = ""
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[0])
	})

	t.Run("invalid fun decl", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            access(E) fun foo() {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[0])
	})

	t.Run("invalid contract field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            contract C {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[0])
	})

	t.Run("invalid contract interface field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            contract interface C {
                access(E) fun foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[0])
	})

	t.Run("invalid event", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource I {
                access(E) event Foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[1])
	})

	t.Run("invalid enum case", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            enum X: UInt8 {
                access(E) case red
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessModifierError{}, errs[0])
	})

	t.Run("missing entitlement declaration fun", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
	})

	t.Run("missing entitlement declaration field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct interface S {
                access(E) let foo: String
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
	})
}

func TestCheckInvalidEntitlementMappingAuth(t *testing.T) {
	t.Parallel()

	t.Run("invalid variable declaration type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            let x: auth(mapping M) &Int = &3 as &Int
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("invalid function parameter type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            fun foo(x: auth(mapping M) &Int) {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("invalid function return type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            fun foo(): auth(mapping M) &Int {
                return &3 as &Int
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("invalid reference expression type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            let x = &1 as auth(mapping M) &Int
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("invalid casting expression type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            let x = &1 as &Int
            let y = x as? auth(mapping M) &Int
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("invalid type argument", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            fun foo(x: Capability<auth(mapping M) &Int>) {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("invalid invocation type argument", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            fun test() {
                Type<auth(mapping M) &Int>()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            resource interface R {
                access(mapping M) let foo: [auth(mapping M) &Int]
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("fun ref field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

			fun test(foo: fun(auth(mapping M) &Int): auth(mapping M) &Int) {}
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[1])
	})

	t.Run("mapped ref unmapped field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            struct interface S {
                access(E) var x: auth(mapping M) &String
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("mapped nonref unmapped field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            struct interface S {
                access(E) var x: fun(auth(mapping M) &String): Int
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("different map", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            entitlement mapping N {
                E -> F
            }

            struct interface S {
                access(mapping M) var x: [auth(mapping N) &String]
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})
}

func TestCheckInvalidEntitlementMappingAccess(t *testing.T) {

	t.Run("invalid fun decl", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            access(mapping M) fun foo() {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[0])
	})

	t.Run("invalid variable decl", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            access(mapping M) var x: String = ""
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[0])
	})

	t.Run("invalid contract field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            contract C {
                access(mapping M) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[0])
	})

	t.Run("invalid contract interface field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            contract interface C {
                access(mapping M) fun foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[0])
	})

	t.Run("invalid event", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            resource I {
                access(mapping M) event Foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidNestedDeclarationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[1])
	})

	t.Run("invalid enum case", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            enum X: UInt8 {
                access(mapping M) case red
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessModifierError{}, errs[0])
	})

	t.Run("invalid struct fun", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            struct S {
                access(mapping M) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("invalid resource fun", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            resource R {
                access(mapping M) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("invalid struct interface fun", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            struct interface S {
                access(mapping M) fun foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("invalid resource interface fun", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            resource interface R {
                access(mapping M) fun foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("invalid struct init", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            struct S {
                access(mapping M) init() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("invalid resource init", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            resource R {
                access(mapping M) init() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("invalid struct interface init", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            struct interface S {
                access(mapping M) init()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("invalid resource interface init", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping M {}

            resource interface R {
                access(mapping M) init()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[0])
	})

	t.Run("missing entitlement mapping declaration fun", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource R {
                access(mapping M) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
	})

	t.Run("missing entitlement mapping declaration field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct interface S {
                access(mapping M) let foo: String
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
	})
}

func TestCheckNonEntitlementAccess(t *testing.T) {

	t.Parallel()

	t.Run("resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource E {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("resource interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource interface E {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("attachment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            attachment E for AnyStruct {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("struct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct E {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("struct interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource E {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("event", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            event E()

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("contract", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract E {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("contract interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            contract interface E {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})

	t.Run("enum", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            enum E: UInt8 {}

            resource R {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementAccessError{}, errs[0])
	})
}

func TestCheckEntitlementInheritance(t *testing.T) {

	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(E) fun foo()
            }

            struct S: I {
                access(E) fun foo() {}
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("valid interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(E) fun foo()
            }

            struct interface S: I {
                access(E) fun foo()
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("valid mapped", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X

            entitlement Y

            entitlement mapping M {
                X -> Y
            }

            struct interface I {
                access(mapping M) let x: [String]
            }

            struct S: I {
                access(mapping M) let x: [String]

                init() {
                    self.x = ["foo"]
                }
            }
        `)

		require.NoError(t, err)
	})

	t.Run("valid mapped interface", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping M {
                X -> Y
            }

            struct interface I {
                access(mapping M) let x: [String]
            }

            struct interface S: I {
                access(mapping M) let x: [String]
            }
        `)

		require.NoError(t, err)
	})

	t.Run("mismatched mapped", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping M {}

            entitlement mapping N {
                X -> Y
            }

            struct interface I {
                access(mapping M) let x: [String]
            }

            struct S: I {
                access(mapping N) let x: [String]

                init() {
                    self.x = []
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("mismatched mapped interfaces", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping M {}

            entitlement mapping N {
                X -> Y
            }

            struct interface I {
                access(mapping M) let x: [String]
            }

            struct interface S: I {
                access(mapping N) let x: [String]
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InterfaceMemberConflictError{}, errs[0])
	})

	t.Run("access(all) subtyping invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(all) fun foo()
            }

            struct S: I {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access(all) subtyping invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(all) var x: String
            }

            struct S: I {
                access(E) var x: String

                init() {
                    self.x = ""
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access(all) supertying invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(E) fun foo()
            }

            struct S: I {
                access(all) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access(all) supertyping invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(E) var x: String
            }

            struct S: I {
                access(all) var x: String
                init() {
                    self.x = ""
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access contract subtyping invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(contract) fun foo()
            }

            struct S: I {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access account subtyping invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(account) fun foo()
            }

            struct S: I {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access account supertying invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(E) fun foo()
            }

            struct S: I {
                access(account) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access contract supertying invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(E) fun foo()
            }

            struct S: I {
                access(contract) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("access(self) supertying invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface I {
                access(E) fun foo()
            }

            struct S: I {
                access(self) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("invalid map subtype with regular conjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            struct interface I {
                access(E, F) var x: [String]
            }

            struct S: I {
                access(mapping M) var x: [String]

                init() {
                    self.x = []
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("invalid map supertype with regular conjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            struct interface I {
                access(mapping M) var x: [String]
            }

            struct S: I {
                access(E, F) var x: [String]

                init() {
                    self.x = []
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("invalid map subtype with regular disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            struct interface I {
                access(E | F) var x: [String]
            }

            struct S: I {
                access(mapping M) var x: [String]

                init() {
                    self.x = []
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("invalid map supertype with regular disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            struct interface I {
                access(mapping M) var x: [String]
            }

            struct S: I {
                access(E | F) var x: [String]

                init() {
                    self.x = []
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("expanded entitlements valid in disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            struct interface I {
                access(E) fun foo()
            }

            struct interface J {
                access(F) fun foo()
            }

            struct S: I, J {
                access(E | F) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
		assert.IsType(t, &sema.ConformanceError{}, errs[1])
	})

	t.Run("more expanded entitlements valid in disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface I {
                access(E | G) fun foo()
            }

            struct S: I {
                access(E | F | G) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("reduced entitlements valid with conjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface I {
                access(E, G) fun foo()
            }

            struct interface J {
                access(E, F) fun foo()
            }

            struct S: I, J {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
		assert.IsType(t, &sema.ConformanceError{}, errs[1])
	})

	t.Run("more reduced entitlements valid with conjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface I {
                access(E, F, G) fun foo()
            }

            struct S: I {
                access(E, F) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("expanded entitlements invalid in conjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            struct interface I {
                access(E) fun foo()
            }

            struct interface J {
                access(F) fun foo()
            }

            struct S: I, J {
                access(E, F) fun foo() {}
            }
        `)

		// this conforms to neither I nor J
		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
		assert.IsType(t, &sema.ConformanceError{}, errs[1])
	})

	t.Run("more expanded entitlements invalid in conjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface I {
                access(E, F) fun foo()
            }

            struct S: I {
                access(E, F, G) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("expanded entitlements invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            struct interface I {
                access(E) fun foo()
            }

            struct interface J {
                access(F) fun foo()
            }

            struct S: I, J {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("reduced entitlements invalid with disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            struct interface I {
                access(E) fun foo()
            }

            struct interface J {
                access(E | F) fun foo()
            }

            struct S: I, J {
                access(E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("more reduced entitlements invalid with disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface I {
                access(E | F | G) fun foo()
            }

            struct S: I {
                access(E | G) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("overlapped entitlements invalid with disjunction", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface J {
                access(E | F) fun foo()
            }

            struct S: J {
                access(E | G) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("overlapped entitlements invalid with disjunction/conjunction subtype", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface J {
                access(E | F) fun foo()
            }

            struct S: J {
                access(E, G) fun foo() {}
            }
        `)

		// implementation is more specific because it requires both, but interface only guarantees one
		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("disjunction/conjunction subtype valid when sets are the same", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct interface J {
                access(E | E) fun foo()
            }

            struct S: J {
                access(E, E) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("overlapped entitlements valid with conjunction/disjunction subtype", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface J {
                access(E, F) fun foo()
            }

            struct S: J {
                access(E | G) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
	})

	t.Run("different entitlements invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            struct interface I {
                access(E) fun foo()
            }

            struct interface J {
                access(F) fun foo()
            }

            struct S: I, J {
                access(E | G) fun foo() {}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.ConformanceError{}, errs[0])
		assert.IsType(t, &sema.ConformanceError{}, errs[1])
	})

	t.Run("default function entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            entitlement mapping M {
                E -> F
            }

            entitlement G

            struct interface I {
                access(mapping M) fun foo(): auth(mapping M) &Int {
                    return &1 as auth(mapping M) &Int
                }
            }

            struct S: I {}

            fun test() {
                let s = S()
                let ref = &s as auth(E) &S
                let i: auth(F) &Int = s.foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 4)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[2])
		assert.IsType(t, &sema.TypeMismatchError{}, errs[3])
	})
}

func TestCheckEntitlementTypeAnnotation(t *testing.T) {

	t.Parallel()

	t.Run("invalid local annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            let x: E = ""
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
		assert.IsType(t, &sema.TypeMismatchError{}, errs[1])
	})

	t.Run("invalid param annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            fun foo(e: E) {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid return annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource interface I {
                fun foo(): E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid field annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource interface I {
                let e: E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid conformance annotation", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource R: E {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidConformanceError{}, errs[0])
	})

	t.Run("invalid array annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            resource interface I {
                let e: [E]
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid fun annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            resource interface I {
                let e: (fun (E): Void)
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid enum conformance", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            enum X: E {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEnumRawTypeError{}, errs[0])
	})

	t.Run("invalid dict annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            resource interface I {
                let e: {E: E}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		// key
		assert.IsType(t, &sema.InvalidDictionaryKeyTypeError{}, errs[0])
		// value
		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[1])
	})

	t.Run("invalid fun annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            resource interface I {
                let e: (fun (E): Void)
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("runtype type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            let e = Type<E>()
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("type arg", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            fun test(storage: auth(Storage) &Account.Storage) {
                let e = storage.load<E>(from: /storage/foo)
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
		// entitlements are not storable either
		assert.IsType(t, &sema.TypeMismatchError{}, errs[1])
	})

	t.Run("intersection", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource interface I {
                let e: {E}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidIntersectedTypeError{}, errs[0])
		assert.IsType(t, &sema.AmbiguousIntersectionTypeError{}, errs[1])
	})

	t.Run("reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource interface I {
                let e: &E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("capability", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource interface I {
                let e: Capability<&E>
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[1])
	})

	t.Run("optional", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            resource interface I {
                let e: E?
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})
}

func TestCheckEntitlementMappingTypeAnnotation(t *testing.T) {

	t.Parallel()

	t.Run("invalid local annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            let x: E = ""
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
		assert.IsType(t, &sema.TypeMismatchError{}, errs[1])
	})

	t.Run("invalid param annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            fun foo(e: E) {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid return annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                fun foo(): E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid field annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                let e: E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid conformance annotation", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource R: E {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidConformanceError{}, errs[0])
	})

	t.Run("invalid array annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                let e: [E]
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid fun annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                let e: (fun (E): Void)
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("invalid enum conformance", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            enum X: E {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEnumRawTypeError{}, errs[0])
	})

	t.Run("invalid dict annot", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                let e: {E: E}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		// key
		assert.IsType(t, &sema.InvalidDictionaryKeyTypeError{}, errs[0])
		// value
		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[1])
	})

	t.Run("runtime type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            let e = Type<E>()
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("type arg", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            fun test(storage: auth(Storage) &Account.Storage) {
                let e = storage.load<E>(from: /storage/foo)
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
		// entitlements are not storable either
		assert.IsType(t, &sema.TypeMismatchError{}, errs[1])
	})

	t.Run("intersection", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                let e: {E}
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidIntersectedTypeError{}, errs[0])
		assert.IsType(t, &sema.AmbiguousIntersectionTypeError{}, errs[1])
	})

	t.Run("reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                let e: &E
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})

	t.Run("capability", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            resource interface I {
                let e: Capability<&E>
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[1])
	})

	t.Run("optional", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}
            resource interface I {
                let e: E?
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DirectEntitlementAnnotationError{}, errs[0])
	})
}

func TestCheckAttachmentEntitlementAccessAnnotation(t *testing.T) {

	t.Parallel()

	t.Run("mapping not allowed", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping E {}

            access(mapping E) attachment A for AnyStruct {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[0])
	})

	t.Run("entitlement set not allowed", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            entitlement F

            access(E, F) attachment A for AnyStruct {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[0])
	})

	t.Run("mapping not allowed in contract", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
        contract C {
            entitlement X

            entitlement Y

            entitlement mapping E {
                X -> Y
            }

            access(mapping E) attachment A for AnyStruct {
                fun foo() {}
            }
        }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[0])
	})

	t.Run("entitlement set not allowed in contract", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
        contract C {
            entitlement E

            access(E) attachment A for AnyStruct {}
        }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[0])
	})

}

func TestCheckEntitlementSetAccess(t *testing.T) {

	t.Parallel()

	runTest := func(refType string, memberName string, valid bool) {
		t.Run(fmt.Sprintf("%s on %s", memberName, refType), func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, fmt.Sprintf(`
                entitlement X
                entitlement Y
                entitlement Z

                struct R {
                    access(all) fun p() {}

                    access(X) fun x() {}
                    access(Y) fun y() {}
                    access(Z) fun z() {}

                    access(X, Y) fun xy() {}
                    access(Y, Z) fun yz() {}
                    access(X, Z) fun xz() {}

                    access(X, Y, Z) fun xyz() {}

                    access(X | Y) fun xyOr() {}
                    access(Y | Z) fun yzOr() {}
                    access(X | Z) fun xzOr() {}

                    access(X | Y | Z) fun xyzOr() {}

                    access(self) fun private() {}
                    access(contract) fun c() {}
                    access(account) fun a() {}
                }

                fun test(ref: %s) {
                    ref.%s()
                }
            `, refType, memberName))

			if valid {
				assert.NoError(t, err)
			} else {
				errs := RequireCheckerErrors(t, err, 1)

				assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
			}
		})
	}

	tests := []struct {
		refType    string
		memberName string
		valid      bool
	}{
		{"&R", "p", true},
		{"&R", "x", false},
		{"&R", "xy", false},
		{"&R", "xyz", false},
		{"&R", "xyOr", false},
		{"&R", "xyzOr", false},
		{"&R", "private", false},
		{"&R", "a", true},
		{"&R", "c", false},

		{"auth(X) &R", "p", true},
		{"auth(X) &R", "x", true},
		{"auth(X) &R", "y", false},
		{"auth(X) &R", "xy", false},
		{"auth(X) &R", "xyz", false},
		{"auth(X) &R", "xyOr", true},
		{"auth(X) &R", "xyzOr", true},
		{"auth(X) &R", "private", false},
		{"auth(X) &R", "a", true},
		{"auth(X) &R", "c", false},

		{"auth(X, Y) &R", "p", true},
		{"auth(X, Y) &R", "x", true},
		{"auth(X, Y) &R", "y", true},
		{"auth(X, Y) &R", "xy", true},
		{"auth(X, Y) &R", "xyz", false},
		{"auth(X, Y) &R", "xyOr", true},
		{"auth(X, Y) &R", "xyzOr", true},
		{"auth(X, Y) &R", "private", false},
		{"auth(X, Y) &R", "a", true},
		{"auth(X, Y) &R", "c", false},

		{"auth(X, Y, Z) &R", "p", true},
		{"auth(X, Y, Z) &R", "x", true},
		{"auth(X, Y, Z) &R", "y", true},
		{"auth(X, Y, Z) &R", "z", true},
		{"auth(X, Y, Z) &R", "xy", true},
		{"auth(X, Y, Z) &R", "xyz", true},
		{"auth(X, Y, Z) &R", "xyOr", true},
		{"auth(X, Y, Z) &R", "xyzOr", true},
		{"auth(X, Y, Z) &R", "private", false},
		{"auth(X, Y, Z) &R", "a", true},
		{"auth(X, Y, Z) &R", "c", false},

		{"auth(X | Y) &R", "p", true},
		{"auth(X | Y) &R", "x", false},
		{"auth(X | Y) &R", "y", false},
		{"auth(X | Y) &R", "xy", false},
		{"auth(X | Y) &R", "xyz", false},
		{"auth(X | Y) &R", "xyOr", true},
		{"auth(X | Y) &R", "xzOr", false},
		{"auth(X | Y) &R", "yzOr", false},
		{"auth(X | Y) &R", "xyzOr", true},
		{"auth(X | Y) &R", "private", false},
		{"auth(X | Y) &R", "a", true},
		{"auth(X | Y) &R", "c", false},

		{"auth(X | Y | Z) &R", "p", true},
		{"auth(X | Y | Z) &R", "x", false},
		{"auth(X | Y | Z) &R", "y", false},
		{"auth(X | Y | Z) &R", "xy", false},
		{"auth(X | Y | Z) &R", "xyz", false},
		{"auth(X | Y | Z) &R", "xyOr", false},
		{"auth(X | Y | Z) &R", "xzOr", false},
		{"auth(X | Y | Z) &R", "yzOr", false},
		{"auth(X | Y | Z) &R", "xyzOr", true},
		{"auth(X | Y | Z) &R", "private", false},
		{"auth(X | Y | Z) &R", "a", true},
		{"auth(X | Y | Z) &R", "c", false},

		{"R", "p", true},
		{"R", "x", true},
		{"R", "y", true},
		{"R", "xy", true},
		{"R", "xyz", true},
		{"R", "xyOr", true},
		{"R", "xzOr", true},
		{"R", "yzOr", true},
		{"R", "xyzOr", true},
		{"R", "private", false},
		{"R", "a", true},
		{"R", "c", false},
	}

	for _, test := range tests {
		runTest(test.refType, test.memberName, test.valid)
	}

}

func TestCheckEntitlementMapAccess(t *testing.T) {

	t.Parallel()

	t.Run("basic", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct Q {
              access(Y) fun foo() {}
          }

          struct interface S {
              access(mapping M) let x: Q
          }

          fun foo(s: auth(X) &{S}) {
              s.x.foo()
          }
        `)

		require.NoError(t, err)
	})

	t.Run("basic, invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct Q {
              access(X) fun foo() {}
          }

          struct interface S {
              access(mapping M) let x: Q
          }

          fun foo(s: auth(X) &{S}) {
              s.x.foo()
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	t.Run("basic with optional access", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct Q {
              access(Y) fun foo() {}
          }

          struct interface S {
              access(mapping M) let x: Q
          }

          fun foo(s: auth(X) &{S}?) {
              s?.x?.foo()
          }
        `)

		require.NoError(t, err)
	})

	t.Run("basic with optional access, invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> X
          }

          struct Q {
              access(Y) fun foo() {}
          }

          struct interface S {
              access(mapping M) let x: Q
          }

          fun foo(s: auth(X) &{S}?) {
              s?.x?.foo()
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	t.Run("basic with optional access return", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct Q {}

          struct interface S {
              access(mapping M) let x: Q
          }

          fun foo(s: auth(X) &{S}?): auth(Y) &Q? {
              return s?.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("owned", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement E
          entitlement F

          entitlement mapping M {
              X -> Y
              E -> F
          }

          struct S {
              access (mapping M) let foo: [Int]

              init() {
                  self.foo = []
              }
          }

          fun test() {
              let s: S? = S()
              let foo: [Int]? = s?.foo
          }
        `)

		require.NoError(t, err)
	})

	t.Run("basic with optional partial map", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement E
          entitlement F

          entitlement mapping M {
              X -> Y
              E -> F
          }

          struct S {
              access(mapping M) let foo: [Int]

              init() {
                  self.foo = []
              }
          }

          fun test() {
              let s: S? = S()
              let ref = &s as auth(X) &S?
              let foo: auth(F, Y) &[Int]? = ref?.foo
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError

		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			"(auth(F, Y) &[Int])?",
			typeMismatchError.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"(auth(Y) &[Int])?",
			typeMismatchError.ActualType.QualifiedString(),
		)
	})

	t.Run("basic with optional function call return invalid", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement E
          entitlement F

          entitlement mapping M {
              X -> Y
              E -> F
          }

          struct S {
              access(mapping M) fun foo(): auth(mapping M) &Int {
                  return &1 as auth(mapping M) &Int
              }
          }

          fun foo(s: auth(X) &S?): auth(X, Y) &Int? {
              return s?.foo()
          }
        `)

		errs := RequireCheckerErrors(t, err, 4)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[2])

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[3], &typeMismatchErr)
		assert.Equal(t,
			"(auth(X, Y) &Int)?",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&Int?",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("multiple outputs", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement E
          entitlement F

          entitlement mapping M {
              X -> Y
              E -> F
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(X | E) &{S}) {
              let x: auth(Y | F) &[Int] = ref.x
              let x2: auth(Y, F) &[Int] = ref.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(Y, F) &[Int]",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"auth(Y | F) &[Int]",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("optional", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct interface S {
              access(mapping M) let x: [Int]?
          }

          fun foo(ref: auth(X) &{S}) {
              let x: auth(Y) &[Int]? = ref.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("do not retain entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(X) &{S}) {
              let x: auth(X) &[Int] = ref.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		// X is not retained in the entitlements for ref
		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(X) &[Int]",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"auth(Y) &[Int]",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("different views", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement A
          entitlement B

          entitlement mapping M {
              X -> Y
              A -> B
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(A) &{S}) {
              let x: auth(Y) &[Int] = ref.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		// access gives B, not Y
		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(Y) &[Int]",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"auth(B) &[Int]",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("safe disjoint", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement A
          entitlement B

          entitlement mapping M {
              X -> Y
              A -> B
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(A | X) &{S}) {
              let x: auth(B | Y) &[Int] = ref.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("unrepresentable disjoint", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement A
          entitlement B
          entitlement C

          entitlement mapping M {
              X -> Y
              X -> C
              A -> B
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(A | X) &{S}) {
              let x = ref.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.UnrepresentableEntitlementMapOutputError{}, errs[0])
	})

	t.Run("unrepresentable disjoint with dedup", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement A
          entitlement B

          entitlement mapping M {
              X -> Y
              X -> B
              A -> B
              A -> Y
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(A | X) &{S}) {
              let x = ref.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		// theoretically this should be allowed, because ((Y & B) | (Y & B)) simplifies to
		// just (Y & B), but this would require us to build in a simplifier for boolean expressions,
		// which is a lot of work for an edge case that is very unlikely to come up

		assert.IsType(t, &sema.UnrepresentableEntitlementMapOutputError{}, errs[0])
	})

	t.Run("multiple output", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          entitlement mapping M {
              X -> Y
              X -> Z
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(X) &{S}) {
              let x: auth(Y, Z) &[Int] = ref.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("unmapped entitlements do not pass through map", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z
          entitlement D

          entitlement mapping M {
              X -> Y
              X -> Z
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(D) &{S}) {
              let x1: auth(D) &[Int] = ref.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(D) &[Int]",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&[Int]",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("multiple output with upcasting", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          entitlement mapping M {
              X -> Y
              X -> Z
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(X) &{S}) {
              let x1: auth(Y) &[Int] = ref.x
              let x2: auth(Y, Z) &[Int] = ref.x
              let x3: auth(Z) &[Int] = ref.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("multiple inputs", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement A
          entitlement B
          entitlement C
          entitlement X
          entitlement Y
          entitlement Z

          entitlement mapping M {
              A -> C
              B -> C
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref1: auth(A) &{S}, ref2: auth(B) &{S}) {
              let x1: auth(C) &[Int] = ref1.x
              let x2: auth(C) &[Int] = ref2.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("multiple inputs and outputs", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement A
          entitlement B
          entitlement C
          entitlement X
          entitlement Y
          entitlement Z

          entitlement mapping M {
              A -> B
              A -> C
              X -> Y
              X -> Z
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(A, X) &{S}) {
              let x: auth(B, C, Y, Z) &[Int] = ref.x
              let upRef = ref as auth(A) &{S}
              let upX: auth(B, C) &[Int] = upRef.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("multiple inputs and outputs mismatch", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement A
          entitlement B
          entitlement C
          entitlement X
          entitlement Y
          entitlement Z

          entitlement mapping M {
              A -> B
              A -> C
              X -> Y
              X -> Z
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: auth(A, X) &{S}) {
              let upRef = ref as auth(A) &{S}
              let upX: auth(X, Y) &[Int] = upRef.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		// access is B & C, not X & Y
		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(X, Y) &[Int]",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"auth(B, C) &[Int]",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("unauthorized", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: &{S}) {
              let x: &[Int] = ref.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("unauthorized downcast", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct interface S {
              access(mapping M) let x: [Int]
          }

          fun foo(ref: &{S}) {
              let x: auth(Y) &[Int] = ref.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		// result is not authorized
		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(Y) &[Int]",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&[Int]",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("basic with init", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          entitlement mapping M {
              X -> Y
              X -> Z
          }

          struct S {
              access(mapping M) let x: [Int]

              init() {
                  self.x = []
              }
          }

          let ref = &S() as auth(X) &S
          let x: auth(Y, Z) &[Int] = ref.x
        `)

		require.NoError(t, err)
	})

	t.Run("basic with update", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          entitlement mapping M {
              X -> Y
              X -> Z
          }

          struct S {
              access(mapping M) var x: [Int]

              init() {
                  self.x = []
              }

              fun updateX(x: [Int]) {
                  self.x = x
              }
          }
        `)

		require.NoError(t, err)
	})

	t.Run("owned set field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(mapping M) var x: [Int]

              init() {
                  self.x = []
              }
          }

          fun test() {
              let s = S()
              s.x = [1]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAssignmentAccessError{}, errs[0])
	})

	t.Run("reference set field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(mapping M) var x: [Int]

              init() {
                  self.x = []
              }
          }

          fun test() {
              let ref = &S() as auth(X) &S
              ref.x = []
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAssignmentAccessError{}, errs[0])
		// TODO: type mismatch error for assignment?
	})
}

func TestCheckAttachmentEntitlements(t *testing.T) {

	t.Parallel()

	t.Run("basic", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          struct S {
              access(Y) fun foo() {}
          }

          attachment A for S {

              access(Y) fun entitled() {
                  let a: auth(Y) &A = self
                  let b: &S = base
              }

              fun unentitled() {
                  let a: auth(X, Y) &A = self // err
                  let b: auth(X) &S = base // err
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(X, Y) &A",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&A",
			typeMismatchErr.ActualType.QualifiedString(),
		)

		require.ErrorAs(t, errs[1], &typeMismatchErr)
		assert.Equal(t,
			"auth(X) &S",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&S",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("base type with too few requirements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          struct S {}

          attachment A for S {

              fun unentitled() {
                  let b: &S = base
              }

              fun entitled() {
                  let b: auth(X, Y) &S = base
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(X, Y) &S",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&S",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("base type with sufficient requirements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X

          struct S {
              access(X) fun foo() {}
          }

          attachment A for S {
              fun unentitled() {
                  let b: &S = base
              }

              access(X) fun entitled() {
                  let b: auth(X) &S = base
              }
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("base type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          struct S {

              access(X) fun foo() {}

              access(Y) fun bar() {}
          }

          attachment A for S {

              fun unentitled() {
                  let b: &S = base
              }

              access(X, Y) fun entitled() {
                  let b: auth(X, Y) &S = base
              }
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("base and self in mapped functions", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(X) fun foo() {}
          }

          attachment A for S {
              access(mapping M) fun foo(): auth(mapping M) &Int {
                  let b: auth(mapping M) &S = base
                  let a: auth(mapping M) &A = self

                  return &1
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 4)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[2])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[3])
	})

	t.Run("invalid base and self in mapped functions", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(X) fun foo() {}
          }

          attachment A for S {
              access(mapping M) fun foo(): auth(mapping M) &Int {
                  let b: auth(Y) &S = base
                  let a: auth(Y) &A = self

                  return &1
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 4)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[1])

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[2], &typeMismatchErr)
		assert.Equal(t,
			"auth(Y) &S",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"auth(mapping M) &S",
			typeMismatchErr.ActualType.QualifiedString(),
		)

		require.ErrorAs(t, errs[3], &typeMismatchErr)
		assert.Equal(t,
			"auth(Y) &A",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"auth(mapping M) &A",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("missing in S", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z
          entitlement E

          struct S {
              access(X) fun foo() {}
              access(Y | Z) let bar: Int
              init() {
                  self.bar = 1
              }
          }

          attachment A for S {
              access(E) fun entitled() {}
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAttachmentEntitlementErr *sema.InvalidAttachmentEntitlementError
		require.ErrorAs(t, errs[0], &invalidAttachmentEntitlementErr)
		assert.Equal(t,
			"E",
			invalidAttachmentEntitlementErr.InvalidEntitlement.QualifiedString(),
		)
	})

	t.Run("missing in set", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement Y
          entitlement Z
          entitlement E

          struct S {
              access(Y, Z) fun foo() {}
          }

          attachment A for S {
              access(Y | E | Z) fun entitled() {}
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAttachmentEntitlementErr *sema.InvalidAttachmentEntitlementError
		require.ErrorAs(t, errs[0], &invalidAttachmentEntitlementErr)
		assert.Equal(t,
			"E",
			invalidAttachmentEntitlementErr.InvalidEntitlement.QualifiedString(),
		)
	})

	t.Run("multiple missing in codomain", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement E
          entitlement F

          struct S {
              access(F) fun foo() {}
          }

          attachment A for S {
              access(F, X, E) fun entitled() {}
          }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		var invalidAttachmentEntitlementErr *sema.InvalidAttachmentEntitlementError
		require.ErrorAs(t, errs[0], &invalidAttachmentEntitlementErr)
		assert.Equal(t,
			"X",
			invalidAttachmentEntitlementErr.InvalidEntitlement.QualifiedString(),
		)

		require.ErrorAs(t, errs[1], &invalidAttachmentEntitlementErr)
		assert.Equal(t,
			"E",
			invalidAttachmentEntitlementErr.InvalidEntitlement.QualifiedString(),
		)
	})

	t.Run("mapped field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(X) fun foo() {}
          }

          attachment A for S {
              access(mapping M) let x: auth(mapping M) &S

              init() {
                  self.x = &S() as auth(Y) &S
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[1])
	})

	t.Run("access(all) decl", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          struct S {}

          attachment A for S {

              access(Y) fun entitled() {}

              access(Y) let entitledField: Int

              access(all) fun unentitled() {
                  let a: auth(Y) &A = self // err
                  let b: auth(X) &S = base // err
              }

              init() {
                  self.entitledField = 3
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 4)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"auth(Y) &A",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&A",
			typeMismatchErr.ActualType.QualifiedString(),
		)

		require.ErrorAs(t, errs[1], &typeMismatchErr)
		require.Equal(t,
			"auth(X) &S",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		require.Equal(t,
			"&S",
			typeMismatchErr.ActualType.QualifiedString(),
		)

		assert.IsType(t, &sema.InvalidAttachmentEntitlementError{}, errs[2])
		assert.IsType(t, &sema.InvalidAttachmentEntitlementError{}, errs[3])
	})

	t.Run("non mapped entitlement decl", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          struct S {}

          access(X) attachment A for S {}
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidEntitlementAccessError{}, errs[0])
	})

}

func TestCheckAttachmentAccessEntitlements(t *testing.T) {

	t.Parallel()

	t.Run("basic owned fully entitled", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          struct S {
              access(Y, Z) fun foo() {}
          }

          attachment A for S {
              access(Y, Z) fun foo() {}
          }

          let s = attach A() to S()
          let a: auth(Y, Z) &A = s[A]!
        `)

		assert.NoError(t, err)
	})

	t.Run("basic owned fully entitled missing X", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          struct S {
              access(Y, Z) fun foo() {}
          }

          attachment A for S {
              access(Y, Z) fun foo() {}
          }

          let s = attach A() to S()
          let a: auth(X, Y, Z) &A = s[A]!
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.TypeMismatchError{}, errs[0])
	})

	t.Run("basic owned intersection fully entitled", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          struct interface I {
              access(Y, Z) fun foo()
          }

          struct S: I {
              access(Y, Z) fun foo() {}
          }

          attachment A for I {
              access(Y, Z) fun foo() {}
          }

          let s: {I} = attach A() to S()
          let a: auth(Y, Z) &A = s[A]!
        `)

		assert.NoError(t, err)
	})

	t.Run("basic owned intersection fully entitled missing X", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y
          entitlement Z

          struct interface I {
              access(Y, Z) fun foo()
          }

          struct S: I {
              access(Y, Z) fun foo() {}
          }

          attachment A for I {
              access(Y, Z) fun foo() {}
          }

          let s: {I} = attach A() to S()
          let a: auth(X, Y, Z) &A = s[A]!
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.TypeMismatchError{}, errs[0])
	})

	t.Run("basic reference mapping", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement E

          struct S {
              access(X, E) fun foo() {}
          }

          attachment A for S {
              access(X, E) fun foo() {}
          }

          let s = attach A() to S()
          let xRef = &s as auth(X) &S
          let eRef = &s as auth(E) &S
          let bothRef = &s as auth(X, E) &S
          let a1: auth(X) &A = xRef[A]!
          let a2: auth(E) &A = eRef[A]!
          let a3: auth(E) &A = xRef[A]! // err
          let a4: auth(X) &A = eRef[A]! // err
          let a5: auth(X, E) &A = bothRef[A]!
        `)

		errs := RequireCheckerErrors(t, err, 2)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"(auth(E) &A)?",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"(auth(X) &A)?",
			typeMismatchErr.ActualType.QualifiedString(),
		)

		require.ErrorAs(t, errs[1], &typeMismatchErr)
		assert.Equal(t,
			"(auth(X) &A)?",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"(auth(E) &A)?",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("access entitled attachment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement Y

          struct S {
              access(Y) fun foo() {}
          }

          attachment A for S {
              access(Y) fun foo() {}
          }

          let s = attach A() to S()
          let ref = &s as &S
          let a1: auth(Y) &A = ref[A]!
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"(auth(Y) &A)?",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&A?",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("access(all) access access(all) attachment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X

          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {}

          access(all) attachment A for S {}

          let s = attach A() to S()
          let ref = &s as &S
          let a1: auth(Y) &A = ref[A]!
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchErr)
		assert.Equal(t,
			"(auth(Y) &A)?",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"&A?",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})

	t.Run("mapped function in attachment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(X) fun foo() {}
          }

          attachment A for S {

              access(mapping M) fun foo(): auth(mapping M) &Int {
                  let s: auth(mapping M) &A = base[A]!
                  return &1
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[2])
	})

	t.Run("invalid base attachment access in mapped function", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(X) fun foo() {}
          }

          attachment A for S {

              access(mapping M) fun foo(): auth(mapping M) &Int {
                  let s: auth(Y) &A? = base[A]
                  return &1
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessError{}, errs[1])

		var typeMismatchErr *sema.TypeMismatchError
		require.ErrorAs(t, errs[2], &typeMismatchErr)
		assert.Equal(t,
			"(auth(Y) &A)?",
			typeMismatchErr.ExpectedType.QualifiedString(),
		)
		assert.Equal(t,
			"(auth(mapping M) &A)?",
			typeMismatchErr.ActualType.QualifiedString(),
		)
	})
}

func TestCheckEntitlementConditions(t *testing.T) {
	t.Parallel()

	t.Run("use of function on owned value", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X

          struct S {
              view access(X) fun foo(): Bool {
                  return true
              }
          }

          fun bar(r: S) {
              pre {
                  r.foo(): ""
              }
              post {
                  r.foo(): ""
              }
              r.foo()
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("use of function on entitled referenced value", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X

          struct S {
              view access(X) fun foo(): Bool {
                  return true
              }
          }

          fun bar(r: auth(X) &S) {
              pre {
                  r.foo(): ""
              }
              post {
                  r.foo(): ""
              }
              r.foo()
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("use of function on unentitled referenced value", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheckWithOptions(t,
			`
              entitlement X

              struct S {
                  view access(X) fun foo(): Bool {
                      return true
                  }
              }

              fun bar(r: &S) {
                  pre {
                      r.foo(): ""
                  }
                  post {
                      r.foo(): ""
                  }
                  r.foo()
              }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 3)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(
			t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.X"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.UnauthorizedAccess,
			invalidAccessErr.PossessedAccess,
		)

		assert.IsType(t, &sema.InvalidAccessError{}, errs[1])

		require.ErrorAs(t, errs[2], &invalidAccessErr)
		assert.Equal(t,
			"add entitlement `X` to your reference",
			invalidAccessErr.SecondaryError(),
		)
	})

	t.Run("result value usage struct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X

          struct S {
              view access(X) fun foo(): Bool {
                  return true
              }
          }

          fun bar(r: S): S {
              post {
                  result.foo(): ""
              }
              return r
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value usage reference", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheckWithOptions(t,
			`
              entitlement X

              struct S {
                  view access(X) fun foo(): Bool {
                      return true
                  }
              }

              fun bar(r: S): &S {
                  post {
                      result.foo(): ""
                  }
                  return &r as auth(X) &S
              }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.X"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.UnauthorizedAccess,
			invalidAccessErr.PossessedAccess,
		)
		assert.Equal(t,
			"add entitlement `X` to your reference",
			invalidAccessErr.SecondaryError(),
		)
	})

	t.Run("result value usage reference authorized", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X

          struct S {
              view access(X) fun foo(): Bool {
                  return true
              }
          }

          fun bar(r: S): auth(X) &S {
              post {
                  result.foo(): ""
              }
              return &r as auth(X) &S
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value usage resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          resource R {
              view access(X) fun foo(): Bool {
                  return true
              }
              view access(X, Y) fun bar(): Bool {
                  return true
              }
          }

          fun bar(r: @R): @R {
              post {
                  result.foo(): ""
                  result.bar(): ""
              }
              return <-r
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("optional result value usage resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          resource R {
              view access(X) fun foo(): Bool {
                  return true
              }
              view access(X, Y) fun bar(): Bool {
                  return true
              }
          }

          fun bar(r: @R): @R? {
              post {
                  result?.foo()!: ""
                  result?.bar()!: ""
              }
              return <-r
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value inherited entitlement resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          resource interface I {
              access(X, Y) view fun foo(): Bool {
                  return true
              }
          }

          resource R: I {}

          fun bar(r: @R): @R {
              post {
                  result.foo(): ""
              }
              return <-r
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value usage unentitled resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          resource R {
              view fun foo(): Bool {
                  return true
              }
          }

          fun bar(r: @R): @R {
              post {
                  result.foo(): ""
              }
              return <-r
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value usage, variable-sized resource array", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource R {}

            fun foo(r: @[R]): @[R] {
                post {
                    bar(result): ""
                }
                return <-r
            }

            // 'result' variable should have all the entitlements available for arrays.
            view fun bar(_ r: auth(Mutate, Insert, Remove) &[R]): Bool {
                return true
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value usage, constant-sized resource array", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource R {}

            fun foo(r: @[R; 5]): @[R; 5] {
                post {
                    bar(result): ""
                }
                return <-r
            }

            // 'result' variable should have all the entitlements available for arrays.
            view fun bar(_ r: auth(Mutate, Insert, Remove) &[R; 5]): Bool {
                return true
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value usage, resource dictionary", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            resource R {}

            fun foo(r: @{String:R}): @{String:R} {
                post {
                    bar(result): ""
                }
                return <-r
            }

            // 'result' variable should have all the entitlements available for dictionaries.
            view fun bar(_ r: auth(Mutate, Insert, Remove) &{String:R}): Bool {
                return true
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("result value inherited interface entitlement resource", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          resource interface I {
              access(X) view fun foo(): Bool {
                  return true
              }
          }

          resource interface J: I {
              access(Y) view fun bar(): Bool {
                  return true
              }
          }

          fun bar(r: @{J}): @{J} {
              post {
                  result.foo(): ""
                  result.bar(): ""
              }
              return <-r
          }
        `)

		assert.NoError(t, err)
	})

	t.Run("result inherited interface method", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          resource interface I {
              access(X, Y) view fun foo(): Bool
          }

          resource interface J: I {
              access(X, Y) view fun foo(): Bool
          }

          fun bar(r: @{J}): @{J} {
              post {
                  result.foo(): ""
              }
              return <-r
          }
        `)

		assert.NoError(t, err)
	})
}

func TestCheckEntitledWriteAndMutateNotAllowed(t *testing.T) {

	t.Parallel()

	t.Run("basic owned", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct S {
                access(E) var x: Int

                init() {
                    self.x = 1
                }
            }

            fun foo() {
                let s = S()
                s.x = 3
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAssignmentAccessError{}, errs[0])
	})

	t.Run("basic authorized", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct S {
                access(E) var x: Int

                init() {
                    self.x = 1
                }
            }

            fun foo() {
                let s = S()
                let ref = &s as auth(E) &S
                ref.x = 3
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAssignmentAccessError{}, errs[0])
	})

	t.Run("mapped owned", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping M {
                X -> Y
            }

            struct S {
                access(mapping M) var x: [Int]

                init() {
                    self.x = []
                }
            }

            fun foo() {
                let s = S()
                s.x = []
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAssignmentAccessError{}, errs[0])
	})

	t.Run("mapped authorized", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X
          entitlement Y

          entitlement mapping M {
              X -> Y
          }

          struct S {
              access(mapping M) var x: [Int]

              init() {
                  self.x = []
              }
          }

          fun foo() {
              let s = S()
              let ref = &s as auth(X) &S
              ref.x = []
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAssignmentAccessError{}, errs[0])
	})

	t.Run("basic mutate", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct S {
                access(E) var x: [Int]

                init() {
                    self.x = [1]
                }
            }

            fun foo() {
                let s = S()
                s.x.append(3)
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("basic authorized", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheckWithOptions(t,
			`
              entitlement E

              struct S {
                  access(E) var x: [Int]

                  init() {
                      self.x = [1]
                  }
              }

              fun foo() {
                  let s = S()
                  let ref = &s as auth(E) &S
                  ref.x.append(3)
              }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					sema.InsertType,
					sema.MutateType,
				},
				sema.Disjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.UnauthorizedAccess,
			invalidAccessErr.PossessedAccess,
		)
		assert.Equal(t,
			"add one of these entitlements to your reference: `Insert` or `Mutate`",
			invalidAccessErr.SecondaryError(),
		)
	})
}

func TestCheckBuiltinEntitlements(t *testing.T) {

	t.Parallel()

	t.Run("builtin", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                access(Mutate) fun foo() {}
                access(Insert) fun bar() {}
                access(Remove) fun baz() {}
            }

            fun main() {
                let s = S()
                let mutableRef = &s as auth(Mutate) &S
                let insertableRef = &s as auth(Insert) &S
                let removableRef = &s as auth(Remove) &S
            }
        `)

		assert.NoError(t, err)
	})

	t.Run("redefine", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Mutate
            entitlement Insert
            entitlement Remove
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.RedeclarationError{}, errs[0])
		assert.IsType(t, &sema.RedeclarationError{}, errs[1])
		assert.IsType(t, &sema.RedeclarationError{}, errs[2])
	})

}

func TestCheckIdentityMapping(t *testing.T) {

	t.Parallel()

	t.Run("owned value", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                access(mapping Identity) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun main() {
                let s = S()

                let res: [Int] = s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("unauthorized reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                access(mapping Identity) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun main() {
                let sRef = &S() as &S

                let resultRef1: &AnyStruct = sRef.foo
                let resultRef2: auth(Insert) &AnyStruct = sRef.foo
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		require.IsType(t, &sema.ReferenceType{}, typeMismatchError.ActualType)

		assert.Equal(t,
			"auth(Insert) &AnyStruct",
			typeMismatchError.ExpectedType.QualifiedString(),
		)
	})

	t.Run("authorized reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                access(mapping Identity) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun main() {
                let sRef = &S() as auth(Insert) &S

                let resultRef1: &AnyStruct = sRef.foo
                let resultRef2: auth(Insert) &AnyStruct = sRef.foo
                let resultRef3: auth(Mutate) &AnyStruct = sRef.foo
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		require.IsType(t, &sema.ReferenceType{}, typeMismatchError.ActualType)

		assert.Equal(t,
			"auth(Mutate) &AnyStruct",
			typeMismatchError.ExpectedType.QualifiedString(),
		)
	})

	t.Run("entitlement set ref", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                access(mapping Identity) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun main() {
                let s = S()

                let ref1 = &s as auth(Insert | Remove) &S
                let resultRef1: auth(Insert | Remove) &[Int] = ref1.foo

                let ref2 = &s as auth(Insert, Remove) &S
                let resultRef2: auth(Insert, Remove) &[Int] = ref2.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("nested, reference", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C

            struct X {
               access(A | B) var s: String

               init() {
                   self.s = "hello"
               }

               access(C) fun foo() {}
            }

            struct Y {

                access(mapping Identity) let x1: X
                access(mapping Identity) let x2: X?

                init() {
                    self.x1 = X()
                    self.x2 = X()
                }
            }

            fun main() {
                let y = Y()
                let x1: X = y.x1
                let x2: X? = y.x2

                let yRef1 = &y as &Y
                yRef1.x1.s
                yRef1.x1.foo()

                let yRef2 = &y as auth(A) &Y
                yRef2.x1.s
                yRef2.x1.foo()

                let yRef3 = &y as auth(B, C) &Y
                yRef3.x1.s
                yRef3.x1.foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)

		assert.Equal(t, "s", invalidAccessErr.Name)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.A"),
					checker.Elaboration.EntitlementType("S.test.B"),
				},
				sema.Disjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.UnauthorizedAccess,
			invalidAccessErr.PossessedAccess,
		)

		require.ErrorAs(t, errs[1], &invalidAccessErr)

		assert.Equal(t, "foo", invalidAccessErr.Name)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.C"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.UnauthorizedAccess,
			invalidAccessErr.PossessedAccess,
		)

		require.ErrorAs(t, errs[2], &invalidAccessErr)

		assert.Equal(t, "foo", invalidAccessErr.Name)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.C"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.A"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.PossessedAccess,
		)
	})

	t.Run("nested, owned", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C

            struct X {
               access(A | B) var s: String

               init() {
                   self.s = "hello"
               }

               access(C) fun foo() {}
            }

            struct Y {

                access(mapping Identity) var x: X

                init() {
                    self.x = X()
                }
            }

            fun main() {
                let y = Y()

                y.x.s
                y.x.foo()
            }
        `)

		require.NoError(t, err)
	})

	t.Run("initializer with owned value", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X

            struct S {
                access(mapping Identity) let x: [String]

                init(_ str: [String]) {
                    self.x = str // this should be possible, as the string array is owned here
                }
            }
        `)

		require.NoError(t, err)
	})

	t.Run("initializer with included Identity", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X

            entitlement mapping M {
                include Identity
            }

            struct S {
                access(mapping M) let x: [String]

                init(_ str: [String]) {
                    self.x = str // this should be possible, as the string array is owned here
                }
            }
        `)

		require.NoError(t, err)
	})
}

func TestCheckMappingDefinitionWithInclude(t *testing.T) {

	t.Parallel()

	t.Run("cannot include non-maps", func(t *testing.T) {
		t.Parallel()

		tests := []string{
			"struct X {}",
			"struct interface X {}",
			"resource X {}",
			"resource interface X {}",
			"contract X {}",
			"contract interface X {}",
			"enum X: Int {}",
			"event X()",
			"entitlement X",
		}
		for _, typeDef := range tests {
			t.Run(typeDef, func(t *testing.T) {
				_, err := ParseAndCheck(t, fmt.Sprintf(`
                    %s
                    entitlement mapping M {
                        include X
                    }
                `, typeDef))

				errs := RequireCheckerErrors(t, err, 1)

				assert.IsType(t, &sema.InvalidEntitlementMappingInclusionError{}, errs[0])
			})
		}
	})

	t.Run("include identity", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                E -> F
                include Identity
                F -> G
            }
        `)

		require.NoError(t, err)

		assert.True(t, checker.Elaboration.EntitlementMapType("S.test.M").IncludesIdentity)
	})

	t.Run("no include identity", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                E -> F
                F -> G
            }
        `)

		require.NoError(t, err)
		require.False(t, checker.Elaboration.EntitlementMapType("S.test.M").IncludesIdentity)
	})

	t.Run("duplicate include", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                include Identity
                include Identity
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DuplicateEntitlementMappingInclusionError{}, errs[0])
	})

	t.Run("duplicate include non-identity", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping X {}

            entitlement mapping M {
                include X
                include Identity
                include X
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.DuplicateEntitlementMappingInclusionError{}, errs[0])
	})

	t.Run("non duplicate across hierarchy", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping Y {
                include X
            }

            entitlement mapping X {}

            entitlement mapping M {
                include X
                include Y
            }
        `)

		require.NoError(t, err)
	})

	t.Run("simple cycle detection", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping Y {
                include Y
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.CyclicEntitlementMappingError{}, errs[0])
	})

	t.Run("complex cycle detection", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement mapping Y {
                include X
            }

            entitlement mapping X {
                include Y
                include Z
            }

            entitlement mapping M {
                include X
                include Y
            }

            entitlement mapping Z {
                include Identity
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.CyclicEntitlementMappingError{}, errs[0])
	})

}

func TestCheckIdentityIncludedMaps(t *testing.T) {

	t.Parallel()

	t.Run("only identity included", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                include Identity
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, F) &S): auth(E, F) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("only identity included error", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                include Identity
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, F) &S): auth(E, F, G) &[Int] {
                return s.foo
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			"auth(E, F) &[Int]",
			typeMismatchError.ActualType.String(),
		)
	})

	t.Run("identity included with relations", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                include Identity
                F -> G
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, F) &S): auth(E, F, G) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("identity included disjoint", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            // this is functionally equivalent to:
            //
            //   entitlement mapping M {
            //      E -> E
            //      F -> F
            //      G -> G
            //      F -> G
            //   }
            //
            entitlement mapping M {
                include Identity
                F -> G
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E | F) &S): &[Int] {
                return s.foo
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		// because the Identity map will always try to create conjunctions of the input with
		// any additional relations, it is functionally impossible to map a disjointly authorized
		// reference through any non-trivial map including the Identity

		assert.IsType(t, &sema.UnrepresentableEntitlementMapOutputError{}, errs[0])
	})
}

func TestCheckGeneralIncludedMaps(t *testing.T) {
	t.Parallel()

	t.Run("basic include", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement X
            entitlement Y

            entitlement mapping M {
                include N
            }

            entitlement mapping N {
                E -> F
                X -> Y
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, X) &S): auth(F, Y) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("multiple includes", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement X
            entitlement Y

            entitlement mapping M {
                include A
                include B
            }

            entitlement mapping A {
                E -> F
            }

            entitlement mapping B {
                X -> Y
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, X) &S): auth(F, Y) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("multiple includes with overlap", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement X
            entitlement Y

            entitlement mapping A {
                E -> F
                F -> X
                X -> Y
            }

            entitlement mapping B {
                X -> Y
            }

            entitlement mapping M {
                include A
                include B
                F -> X
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, X, F) &S): auth(F, Y, X) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("multilayer include", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement X
            entitlement Y

            entitlement mapping M {
                include B
            }

            entitlement mapping B {
                include A
                X -> Y
            }

            entitlement mapping A {
                E -> F
                F -> X
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, X, F) &S): auth(F, Y, X) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("diamond include", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement X
            entitlement Y

            entitlement mapping M {
                include B
                include C
            }

            entitlement mapping C {
                include A
                X -> Y
            }

            entitlement mapping B {
                F -> X
                include A
            }

            entitlement mapping A {
                E -> F
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, X, F) &S): auth(F, Y, X) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("multilayer include identity", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement X
            entitlement Y

            entitlement mapping M {
                include B
            }

            entitlement mapping B {
                include A
                X -> Y
            }

            entitlement mapping A {
                include Identity
                E -> F
                F -> X
            }

            struct S {
                access(mapping M) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun foo(s: auth(E, X, F) &S): auth(E, F, Y, X) &[Int] {
                return s.foo
            }
        `)

		require.NoError(t, err)

		assert.True(t, checker.Elaboration.EntitlementMapType("S.test.A").IncludesIdentity)
		assert.True(t, checker.Elaboration.EntitlementMapType("S.test.B").IncludesIdentity)
		assert.True(t, checker.Elaboration.EntitlementMapType("S.test.M").IncludesIdentity)
	})
}

func TestCheckEntitlementErrorReporting(t *testing.T) {

	t.Parallel()

	t.Run("three or more conjunction", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheckWithOptions(t,
			`
                entitlement X
                entitlement Y
                entitlement Z
                entitlement A
                entitlement B

                struct S {
                    view access(X, Y, Z) fun foo(): Bool {
                        return true
                    }
                }

                fun bar(r: auth(A, B) &S) {
                    r.foo()
                }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.X"),
					checker.Elaboration.EntitlementType("S.test.Y"),
					checker.Elaboration.EntitlementType("S.test.Z"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.A"),
					checker.Elaboration.EntitlementType("S.test.B"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.PossessedAccess,
		)
		assert.Equal(t,
			"add all of these entitlements to your reference: `X`, `Y`, and `Z`",
			invalidAccessErr.SecondaryError(),
		)
	})

	t.Run("has one entitlement of three", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheckWithOptions(t,
			`
              entitlement X
              entitlement Y
              entitlement Z
              entitlement A
              entitlement B

              struct S {
                  view access(X, Y, Z) fun foo(): Bool {
                      return true
                  }
              }

              fun bar(r: auth(A, B, Y) &S) {
                  r.foo()
              }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.X"),
					checker.Elaboration.EntitlementType("S.test.Y"),
					checker.Elaboration.EntitlementType("S.test.Z"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.A"),
					checker.Elaboration.EntitlementType("S.test.B"),
					checker.Elaboration.EntitlementType("S.test.Y"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.PossessedAccess,
		)
		assert.Equal(t,
			"add all of these entitlements to your reference: `X` and `Z`",
			invalidAccessErr.SecondaryError(),
		)
	})

	t.Run("has one entitlement of three", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheckWithOptions(t,
			`
              entitlement X
              entitlement Y
              entitlement Z
              entitlement A
              entitlement B

              struct S {
                  view access(X | Y | Z) fun foo(): Bool {
                      return true
                  }
              }

              fun bar(r: auth(A, B) &S) {
                  r.foo()
              }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.X"),
					checker.Elaboration.EntitlementType("S.test.Y"),
					checker.Elaboration.EntitlementType("S.test.Z"),
				},
				sema.Disjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.A"),
					checker.Elaboration.EntitlementType("S.test.B"),
				},
				sema.Conjunction,
			),
			invalidAccessErr.PossessedAccess,
		)
		assert.Equal(t,
			"add one of these entitlements to your reference: `X`, `Y`, or `Z`",
			invalidAccessErr.SecondaryError(),
		)
	})

	t.Run("no suggestion for disjoint possession set", func(t *testing.T) {
		t.Parallel()

		checker, err := ParseAndCheckWithOptions(t, `
              entitlement X
              entitlement Y
              entitlement Z
              entitlement A
              entitlement B

              struct S {
                  view access(X | Y | Z) fun foo(): Bool {
                      return true
                  }
              }

              fun bar(r: auth(A | B) &S) {
                  r.foo()
              }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.X"),
					checker.Elaboration.EntitlementType("S.test.Y"),
					checker.Elaboration.EntitlementType("S.test.Z"),
				},
				sema.Disjunction,
			),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					checker.Elaboration.EntitlementType("S.test.A"),
					checker.Elaboration.EntitlementType("S.test.B"),
				},
				sema.Disjunction,
			),
			invalidAccessErr.PossessedAccess,
		)
		assert.Equal(t,
			"ensure your reference has the required authorization by using the appropriate access modifier or entitlement",
			invalidAccessErr.SecondaryError(),
		)
	})

	t.Run("no suggestion for self access requirement", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheckWithOptions(t,
			`
                entitlement A
                entitlement B

                struct S {
                    view access(self) fun foo(): Bool {
                        return true
                    }
                }

                fun bar(r: auth(A, B) &S) {
                    r.foo()
                }
            `,
			ParseAndCheckOptions{
				CheckerConfig: &sema.Config{
					SuggestionsEnabled: true,
				},
			},
		)

		errs := RequireCheckerErrors(t, err, 1)

		var invalidAccessErr *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessErr)
		assert.Equal(t,
			sema.PrimitiveAccess(ast.AccessSelf),
			invalidAccessErr.RestrictingAccess,
		)
		assert.Equal(t,
			nil,
			invalidAccessErr.PossessedAccess,
		)
		assert.Equal(
			t,
			"ensure your reference has the required authorization by using the appropriate access modifier or entitlement",
			invalidAccessErr.SecondaryError(),
		)
	})
}

func TestCheckEntitlementOptionalChaining(t *testing.T) {

	t.Parallel()

	t.Run("optional chain function call", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X

            struct S {
                access(X) fun foo() {}
            }

            fun bar(r: &S?) {
                r?.foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	t.Run("optional chain field access", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            struct S {
                access(X, Y) let foo: Int

                init() {
                    self.foo = 0
                }
            }

            fun bar(r: auth(X) &S?) {
                r?.foo
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	t.Run("optional chain non-reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            struct S {
                access(X, Y) let foo: Int
                init() {
                    self.foo = 0
                }
            }

            fun bar(r: S?) {
                r?.foo
            }
        `)

		require.NoError(t, err)
	})

	t.Run("optional chain mapping", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping E {
                X -> Y
            }

            struct S {
                access(mapping E) let foo: [Int]

                init() {
                    self.foo = []
                }
            }

            fun bar(r: auth(X) &S?): auth(Y) &[Int]? {
                return r?.foo
            }
        `)

		require.NoError(t, err)
	})
}

func TestCheckEntitlementMissingInMap(t *testing.T) {

	t.Parallel()

	t.Run("missing type", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X

            entitlement mapping M {
                NonExistingEntitlement -> X
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.NotDeclaredError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[1])
	})

	t.Run("non entitlement type", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement X

          entitlement mapping M {
              Int -> X
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidNonEntitlementTypeInMappingError{}, errs[0])
	})
}

func TestCheckEntitlementMappingEscalation(t *testing.T) {

	t.Parallel()

	t.Run("escalate", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping M {
                X -> Insert
                Y -> Remove
            }

            struct S {
                access(mapping M) var member: auth(mapping M) &[Int]?

                init() {
                    self.member = nil
                }

                fun grantRemovePrivileges(param: auth(Insert) &[Int]) {
                    var selfRef = &self as auth(X) &S
                    selfRef.member = param
                }
            }

            fun main() {
                var arr: [Int] = [123]
                var arrRef = &arr as auth(Insert) &[Int]
                let s = S()
                s.grantRemovePrivileges(param: arrRef)
                s.member?.removeLast()
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[1])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[2])
	})

	t.Run("escalate 2", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y
            entitlement Z

            entitlement mapping M {
                X -> Z
                X -> Y
            }

            struct Attacker {
                access(mapping Identity) var s: auth(mapping Identity) &AnyStruct

                init(_ a: auth(Z) &AnyStruct) {
                    self.s = a
                }
            }

            struct Nested {
                access(X | Y) fun foo() {}
                access(X | Z) fun bar() {}
            }

            struct Attackee {
                access(mapping M) let nested: Nested
                init() {
                    self.nested = Nested()
                }
            }

            fun main() {
                let attackee = Attackee()
                let attackeeRef = &attackee as auth(Z) &Attackee
                let attacker = Attacker(attackeeRef)
                let attackerRef = &attacker as auth(X) &Attacker
                let exploit: auth(X) &Attackee = attackerRef.s as! auth(X) &Attackee
                exploit.nested.foo()
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[1])
	})

	t.Run("field assign", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping M {
                X -> Insert
                Y -> Remove
            }

            struct S {
                access(mapping M) var member: auth(mapping M) &[Int]?

                init() {
                    self.member = nil
                }

                fun grantRemovePrivileges(sRef: auth(X) &S, param: auth(Insert) &[Int]) {
                    sRef.member = param
                }
            }

            fun main() {
                var arr: [Int] = [123]
                var arrRef = &arr as auth(Insert) &[Int]
                let s = S()
                s.grantRemovePrivileges(sRef: &s as auth(X) &S, param: arrRef)
                s.member?.removeLast()
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[1])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[2])
	})

	t.Run("double nesting", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement X
            entitlement Y

            entitlement mapping M {
                X -> Y
            }

            struct S {
                access(Y) var i: Int

                init() {
                    self.i = 11
                }

                fun bar(_ t: &T) {
                    // the t.s here should produce an unauthorized s reference which cannot modify i
                    // i.e. this should be the same as
                    //     let ref = t.s
                    //     ref. i =2
                    t.s.i = 2
                }
            }

            struct T {
                access(mapping M) var s: auth(mapping M) &S

                init() {
                    self.s = &S()
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[2])
	})

	t.Run("member expression in indexing assignment", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

            entitlement X

            entitlement mapping M {
                X -> Insert
            }

            struct S {
                access(mapping M) var arrayRefMember: auth(mapping M) &[Int]

                init() {
                    self.arrayRefMember = &[123]
                }
            }

            fun main() {
                var unauthedStructRef = &S() as &S
                unauthedStructRef.arrayRefMember[0] = 456
            }
    `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[1])
		assert.IsType(t, &sema.UnauthorizedReferenceAssignmentError{}, errs[2])
	})

	t.Run("function call in indexer", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

            entitlement X
            entitlement Y

            entitlement mapping M {
                X -> Y
            }

            struct A {
                access(mapping M) fun foo(): auth(mapping M) &Int {
                    return &1
                }
            }

            fun bar(_ ref: auth(Y) &Int): Int {
                return *ref
            }

            fun main() {
                var x: [Int] = []
                let a = &A() as &A
                x[bar(a.foo())] = 456
            }
    `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[1])
		assert.IsType(t, &sema.TypeMismatchError{}, errs[2])
	})

	t.Run("member expression in indexer", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

            entitlement X
            entitlement Y

            entitlement mapping M {
                X -> Y
            }

            struct A {
                access(mapping M) let b: B
                init() {
                    self.b = B()
                }
            }

            struct B {}

            fun bar(_ b: auth(Y) &B): Int {
                return 1
            }

            fun main() {
                var x: [Int] = []
                let a = &A() as &A
                x[bar(a.b)] = 456
            }
    `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.TypeMismatchError{}, errs[0])
	})

	t.Run("capture function", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

            entitlement X

            entitlement mapping M {
                X -> Insert
            }

            struct S {
                access(mapping M) var arrayRefMember: auth(mapping M) &[Int]

                init() {
                    self.arrayRefMember = &[123]
                }
            }

            fun captureFunction(_ f: fun(): Int): Int {
                f()
                return 1
            }

            fun main() {
                var unauthedStructRef = &S() as &S
                var dict: {Int: Int} = {}
                dict[captureFunction(unauthedStructRef.arrayRefMember.removeLast)] = 1
            }
    `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[1])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[2])
	})

	t.Run("capture reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

                entitlement X

                entitlement mapping M {
                    X -> Insert
                }

                struct S {
                    access(mapping M) var arrayRefMember: auth(mapping M) &[Int]
                    init() {
                        self.arrayRefMember = &[123]
                    }
                }

                fun captureReference( _ ref: auth(Insert, Remove) &[Int]): Int {
                    ref.removeLast()
                    return 1
                }

                fun main() {
                    var unauthedStructRef = &S() as &S
                    var dict: {Int: Int} = {}
                    dict[captureReference(unauthedStructRef.arrayRefMember)] = 1
                }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[1])
		assert.IsType(t, &sema.TypeMismatchError{}, errs[2])
	})

}

func TestCheckEntitlementMappingComplexFields(t *testing.T) {

	t.Parallel()

	t.Run("array mapped field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }

            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) let arr: [&InnerObj]

                init() {
                    self.arr = [&InnerObj()]
                }
            }

            fun foo() {
                let x: auth(Inner1, Inner2) &InnerObj = Carrier().arr[0]
                x.first()
                x.second()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.TypeMismatchError{}, errs[0])
	})

	t.Run("array mapped field via reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }

            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) let arr: [auth(mapping MyMap) &InnerObj]

                init() {
                    self.arr = [&InnerObj()]
                }
            }

            fun foo() {
                let ref = &Carrier() as auth(Outer1) &Carrier
                let x = ref.arr[0]
                x.first()
                x.second()
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[2])
	})

	t.Run("array mapped function", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }

            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) fun getArr(): [auth(mapping MyMap) &InnerObj] {
                    return [&InnerObj()]
                }
            }

            fun foo() {
                let ref = &Carrier() as auth(Outer1) &Carrier
                let x = ref.getArr()[0]
                x.first()
                x.second()
            }
        `)

		errs := RequireCheckerErrors(t, err, 4)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[2])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[3])
	})

	t.Run("array mapped field escape", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }
            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) let arr: [auth(mapping MyMap) &InnerObj]

                init() {
                    self.arr = [&InnerObj()]
                }
            }

            struct TranslatorStruct {
                access(self) var carrier: &Carrier

                access(mapping MyMap) fun translate(): auth(mapping MyMap) &InnerObj {
                    return self.carrier.arr[0] // no type mismatch, return type is effectively unauthorized
                }

                init(_ carrier: &Carrier) {
                    self.carrier = carrier
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[1])
		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[2])
	})

	t.Run("dictionary mapped field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }

            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) let dict: {String: auth(mapping MyMap) &InnerObj}

                init() {
                    self.dict = {"": &InnerObj()}
                }
            }

            fun foo() {
                let x: auth(Inner1, Inner2) &InnerObj = Carrier().dict[""]!
                x.first()
                x.second()
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.TypeMismatchError{}, errs[1])
	})

	t.Run("dictionary mapped field via reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }

            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) let dict: {String: auth(mapping MyMap) &InnerObj}

                init() {
                    self.dict = {"": &InnerObj()}
                }
            }

            fun foo() {
                let ref = &Carrier() as auth(Outer1) &Carrier
                let x = ref.dict[""]!
                x.first()
                x.second()
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[2])
	})

	t.Run("array mapped function", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }
            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) fun getDict(): {String: auth(mapping MyMap) &InnerObj} {
                    return {"": &InnerObj()}
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 2)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[1])
	})

	t.Run("lambda mapped array field", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }

            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct Carrier {
                access(mapping MyMap) let fnArr: [fun(auth(mapping MyMap) &InnerObj): auth(mapping MyMap) &InnerObj]

                init() {
                    let innerObj = &InnerObj() as auth(Inner1, Inner2) &InnerObj
                    self.fnArr = [
                        fun(_ x: &InnerObj): auth(Inner1, Inner2) &InnerObj {
                            return innerObj
                        }
                    ]
                }
            }

            fun foo() {
                let x = (&Carrier() as auth(Outer1) &Carrier).fnArr[0]

                x(&InnerObj() as auth(Inner1) &InnerObj).first()

                x(&InnerObj() as auth(Inner2) &InnerObj).first()

                x(&InnerObj() as auth(Inner1) &InnerObj).second()
            }

        `)

		errs := RequireCheckerErrors(t, err, 5)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[1])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[2])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[3])
		assert.IsType(t, &sema.InvalidAccessError{}, errs[4])
	})

	t.Run("lambda escape", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement Inner1
            entitlement Inner2
            entitlement Outer1
            entitlement Outer2

            entitlement mapping MyMap {
                Outer1 -> Inner1
                Outer2 -> Inner2
            }

            struct InnerObj {
                access(Inner1) fun first(): Int { return 9999 }
                access(Inner2) fun second(): Int { return 8888 }
            }

            struct FuncGenerator {
                access(mapping MyMap) fun generate(): auth(mapping MyMap) &Int? {
                    // cannot declare lambda with mapped entitlement
                    fun innerFunc(_ param: auth(mapping MyMap) &InnerObj): Int {
                        return 123
                    }
                    var f = innerFunc // will fail if we're called via a reference
                    return nil
                }
            }

            fun test() {
                (&FuncGenerator() as auth(Outer1) &FuncGenerator).generate()
            }
        `)

		errs := RequireCheckerErrors(t, err, 3)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
		assert.IsType(t, &sema.InvalidNonFieldMappingAccessError{}, errs[1])
		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[2])
	})
}

func TestCheckInvalidAuthMapping(t *testing.T) {

	t.Parallel()

	t.Run("variable", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            let x: auth(mapping Identity) &Int = &1 as &Int
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("field", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                let x: auth(mapping Identity) &Int

                init() {
                    self.x = &1 as &Int
                }
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("function parameter type", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            fun test(x: auth(mapping Identity) &Int) {}
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("function return type", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            fun test(): auth(mapping Identity) &Int {
                return &1 as &Int
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("casting", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            fun test(x: AnyStruct) {
                x as! auth(mapping Identity) &Int
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})

	t.Run("type argument", func(t *testing.T) {

		t.Parallel()

		_, err := ParseAndCheck(t, `
            fun test() {
                Type<auth(mapping Identity) &Int>()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAuthorizationError{}, errs[0])
	})
}

func TestCheckNestedReferenceMemberAccess(t *testing.T) {

	t.Parallel()

	t.Run("struct entitlement escalation", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

          entitlement E

          struct T {
              access(E) fun foo() {}
          }

          struct S {
              access(mapping Identity) var ref: AnyStruct

              init(_ a: AnyStruct){
                  self.ref = a
              }
          }

          fun test() {
              let t = T()
              let pubTRef = &t as &T
              var s = &S(pubTRef) as auth(E) &S
              var tRef = s.ref as! auth(E) &T
              tRef.foo()
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[0])
	})

	t.Run("entitled struct escalation", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

          entitlement E

          struct T {
              access(E) fun foo() {}
          }

          struct S {
              access(mapping Identity) var ref: AnyStruct

              init(_ a: AnyStruct){
                  self.ref = a
              }
          }

          fun test() {
              let t = T()
              let pubTRef = &t as auth(E) &T
              var s = &S(pubTRef) as auth(E) &S
              var member = s.ref
              var tRef = member as! auth(E) &T
              tRef.foo()
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[0])
	})

	t.Run("resource entitlement escalation", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `

          entitlement E

          resource R {
              access(E) fun foo() {}
          }

          struct S {
              access(mapping Identity) var ref: AnyStruct

              init(_ a: AnyStruct){
                  self.ref = a
              }
          }

          fun test() {
              let r <- create R()
              let pubRef = &r as &R
              var s = &S(pubRef) as auth(E) &S
              var entitledRef = s.ref as! auth(E) &R
              entitledRef.foo()

              destroy r
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[0])
	})
}

func TestCheckNestedReferenceAuthorizationIntersection(t *testing.T) {

	t.Parallel()

	// Arrays: basic intersection

	t.Run("array, unauth outer, auth inner", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let array: [auth(E) &Int] = [&1 as auth(E) &Int]
              let arrayRef: &[auth(E) &Int] =
                  &array as &[auth(E) &Int]

              // Unauthorized ∩ auth(E) = unauthorized
              let ref: &Int = arrayRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, unauth outer, auth inner, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let array: [auth(E) &Int] = [&1 as auth(E) &Int]
              let arrayRef: &[auth(E) &Int] =
                  &array as &[auth(E) &Int]

              // Unauthorized ∩ auth(E) = unauthorized.
              // Cannot assign &Int to auth(E) &Int.
              let ref: auth(E) &Int = arrayRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.E)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("array, matching entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let array: [auth(E) &Int] = [&1 as auth(E) &Int]
              let arrayRef: auth(E) &[auth(E) &Int] =
                  &array as auth(E) &[auth(E) &Int]

              // auth(E) ∩ auth(E) = auth(E)
              let ref: auth(E) &Int = arrayRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, partial intersection", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let array: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
              let arrayRef: auth(E, F) &[auth(F, G) &Int] =
                  &array as auth(E, F) &[auth(F, G) &Int]

              // auth(E, F) ∩ auth(F, G) = auth(F)
              let ref: auth(F) &Int = arrayRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, partial intersection, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let array: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
              let arrayRef: auth(E, F) &[auth(F, G) &Int] =
                  &array as auth(E, F) &[auth(F, G) &Int]

              // auth(E, F) ∩ auth(F, G) = auth(F).
              // Cannot assign auth(F) &Int to auth(F, G) &Int.
              let ref: auth(F, G) &Int = arrayRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.F,S.test.G)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("auth(S.test.F)&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("array, disjoint entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let array: [auth(F) &Int] = [&1 as auth(F) &Int]
              let arrayRef: auth(E) &[auth(F) &Int] =
                  &array as auth(E) &[auth(F) &Int]

              // auth(E) ∩ auth(F) = empty
              let ref: &Int = arrayRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, disjoint entitlements, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let array: [auth(F) &Int] = [&1 as auth(F) &Int]
              let arrayRef: auth(E) &[auth(F) &Int] =
                  &array as auth(E) &[auth(F) &Int]

              // auth(E) ∩ auth(F) = empty.
              // Cannot assign &Int to auth(F) &Int.
              let ref: auth(F) &Int = arrayRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.F)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Arrays: recursive intersection

	t.Run("array, nested container, unauth outer, inner references intersected", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
              let outer: [[auth(E) &Int]] = [inner]
              let outerRef: &[[auth(E) &Int]] =
                  &outer as &[[auth(E) &Int]]

              // Unauthorized outer: inner auth(E) references are also intersected.
              // Unauthorized ∩ auth(E) = unauthorized.
              let ref: &[&Int] = outerRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, nested container, unauth outer, inner references intersected, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
              let outer: [[auth(E) &Int]] = [inner]
              let outerRef: &[[auth(E) &Int]] =
                  &outer as &[[auth(E) &Int]]

              // Inner auth(E) is stripped by unauthorized outer.
              // Cannot assign &[&Int] to &[auth(E) &Int].
              let ref: &[auth(E) &Int] = outerRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("&[auth(S.test.E)&Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[&Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("array, nested container, auth outer, inner references preserved", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
              let outer: [[auth(E) &Int]] = [inner]
              let outerRef: auth(E) &[[auth(E) &Int]] =
                  &outer as auth(E) &[[auth(E) &Int]]

              // auth(E) ∩ auth(E) = auth(E): inner references preserved.
              let ref: &[auth(E) &Int] = outerRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, nested container, partial intersection of inner references", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let inner: [auth(E, F) &Int] = [&1 as auth(E, F) &Int]
              let outer: [[auth(E, F) &Int]] = [inner]
              let outerRef: auth(E) &[[auth(E, F) &Int]] =
                  &outer as auth(E) &[[auth(E, F) &Int]]

              // auth(E) ∩ auth(E, F) = auth(E)
              let ref: &[auth(E) &Int] = outerRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, nested container, partial intersection of inner references, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let inner: [auth(E, F) &Int] = [&1 as auth(E, F) &Int]
              let outer: [[auth(E, F) &Int]] = [inner]
              let outerRef: auth(E) &[[auth(E, F) &Int]] =
                  &outer as auth(E) &[[auth(E, F) &Int]]

              // auth(E) ∩ auth(E, F) = auth(E).
              // Cannot assign &[auth(E) &Int] to &[auth(E, F) &Int].
              let ref: &[auth(E, F) &Int] = outerRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("&[auth(S.test.E,S.test.F)&Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[auth(S.test.E)&Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("array, nested reference, cascading intersection, all empty", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
              let array: [auth(F) &[auth(E) &Int]] = [
                  &inner as auth(F) &[auth(E) &Int]
              ]
              let arrayRef: auth(E) &[auth(F) &[auth(E) &Int]] =
                  &array as auth(E) &[auth(F) &[auth(E) &Int]]

              // Top-level: auth(E) ∩ auth(F) = empty.
              // Cascades: empty ∩ auth(E) = empty.
              let ref: &[&Int] = arrayRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, nested reference, cascading intersection, narrowing", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let inner: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
              let array: [auth(E, F) &[auth(F, G) &Int]] = [
                  &inner as auth(E, F) &[auth(F, G) &Int]
              ]
              let arrayRef: auth(E, F, G) &[auth(E, F) &[auth(F, G) &Int]] =
                  &array as auth(E, F, G) &[auth(E, F) &[auth(F, G) &Int]]

              // Top-level: auth(E, F, G) ∩ auth(E, F) = auth(E, F).
              // Cascades: auth(E, F) ∩ auth(F, G) = auth(F).
              let ref: auth(E, F) &[auth(F) &Int] = arrayRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, nested reference, cascading intersection, narrowing, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let inner: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
              let array: [auth(E, F) &[auth(F, G) &Int]] = [
                  &inner as auth(E, F) &[auth(F, G) &Int]
              ]
              let arrayRef: auth(E, F, G) &[auth(E, F) &[auth(F, G) &Int]] =
                  &array as auth(E, F, G) &[auth(E, F) &[auth(F, G) &Int]]

              // Top-level: auth(E, F, G) ∩ auth(E, F) = auth(E, F).
              // Cascades: auth(E, F) ∩ auth(F, G) = auth(F).
              // Cannot assign auth(E, F) &[auth(F) &Int] to auth(E, F) &[auth(F, G) &Int].
              let ref: auth(E, F) &[auth(F, G) &Int] = arrayRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.E,S.test.F)&[auth(S.test.F,S.test.G)&Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("auth(S.test.E,S.test.F)&[auth(S.test.F)&Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Dictionaries: basic intersection

	t.Run("dictionary, unauth outer, auth inner", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let dict: {String: auth(E) &Int} = {"a": &1 as auth(E) &Int}
              let dictRef: &{String: auth(E) &Int} =
                  &dict as &{String: auth(E) &Int}

              // Unauthorized ∩ auth(E) = unauthorized
              let ref: (&Int)? = dictRef["a"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, unauth outer, auth inner, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let dict: {String: auth(E) &Int} = {"a": &1 as auth(E) &Int}
              let dictRef: &{String: auth(E) &Int} =
                  &dict as &{String: auth(E) &Int}

              // Unauthorized ∩ auth(E) = unauthorized.
              // Cannot assign (&Int)? to (auth(E) &Int)?.
              let ref: (auth(E) &Int)? = dictRef["a"]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("(auth(S.test.E)&Int)?"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("(&Int)?"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("dictionary, matching entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let dict: {String: auth(E) &Int} = {"a": &1 as auth(E) &Int}
              let dictRef: auth(E) &{String: auth(E) &Int} =
                  &dict as auth(E) &{String: auth(E) &Int}

              // auth(E) ∩ auth(E) = auth(E)
              let ref: (auth(E) &Int)? = dictRef["a"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, partial intersection", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let dict: {String: auth(F, G) &Int} = {"a": &1 as auth(F, G) &Int}
              let dictRef: auth(E, F) &{String: auth(F, G) &Int} =
                  &dict as auth(E, F) &{String: auth(F, G) &Int}

              // auth(E, F) ∩ auth(F, G) = auth(F)
              let ref: (auth(F) &Int)? = dictRef["a"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, partial intersection, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let dict: {String: auth(F, G) &Int} = {"a": &1 as auth(F, G) &Int}
              let dictRef: auth(E, F) &{String: auth(F, G) &Int} =
                  &dict as auth(E, F) &{String: auth(F, G) &Int}

              // auth(E, F) ∩ auth(F, G) = auth(F).
              // Cannot assign (auth(F) &Int)? to (auth(F, G) &Int)?.
              let ref: (auth(F, G) &Int)? = dictRef["a"]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("(auth(S.test.F,S.test.G)&Int)?"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("(auth(S.test.F)&Int)?"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("dictionary, disjoint entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let dict: {String: auth(F) &Int} = {"a": &1 as auth(F) &Int}
              let dictRef: auth(E) &{String: auth(F) &Int} =
                  &dict as auth(E) &{String: auth(F) &Int}

              // auth(E) ∩ auth(F) = empty
              let ref: (&Int)? = dictRef["a"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, disjoint entitlements, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let dict: {String: auth(F) &Int} = {"a": &1 as auth(F) &Int}
              let dictRef: auth(E) &{String: auth(F) &Int} =
                  &dict as auth(E) &{String: auth(F) &Int}

              // auth(E) ∩ auth(F) = empty.
              // Cannot assign (&Int)? to (auth(F) &Int)?.
              let ref: (auth(F) &Int)? = dictRef["a"]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("(auth(S.test.F)&Int)?"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("(&Int)?"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Dictionaries: recursive intersection

	t.Run("dictionary, nested container, unauth outer, inner references intersected", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let inner: {String: auth(E) &Int} = {"a": &1 as auth(E) &Int}
              let outer: {String: {String: auth(E) &Int}} = {"x": inner}
              let outerRef: &{String: {String: auth(E) &Int}} =
                  &outer as &{String: {String: auth(E) &Int}}

              // Unauthorized outer: inner auth(E) references are also intersected.
              // Unauthorized ∩ auth(E) = unauthorized.
              let ref: (&{String: &Int})? = outerRef["x"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, nested container, unauth outer, inner references intersected, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let inner: {String: auth(E) &Int} = {"a": &1 as auth(E) &Int}
              let outer: {String: {String: auth(E) &Int}} = {"x": inner}
              let outerRef: &{String: {String: auth(E) &Int}} =
                  &outer as &{String: {String: auth(E) &Int}}

              // Inner auth(E) is stripped by unauthorized outer.
              // Cannot assign (&{String: &Int})? to (&{String: auth(E) &Int})?.
              let ref: (&{String: auth(E) &Int})? = outerRef["x"]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("(&{String:auth(S.test.E)&Int})?"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("(&{String:&Int})?"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("dictionary, nested container, auth outer, inner references preserved", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let inner: {String: auth(E) &Int} = {"a": &1 as auth(E) &Int}
              let outer: {String: {String: auth(E) &Int}} = {"x": inner}
              let outerRef: auth(E) &{String: {String: auth(E) &Int}} =
                  &outer as auth(E) &{String: {String: auth(E) &Int}}

              // auth(E) ∩ auth(E) = auth(E): inner references preserved.
              let ref: (&{String: auth(E) &Int})? = outerRef["x"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, nested container, partial intersection of inner references", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let inner: {String: auth(E, F) &Int} = {"a": &1 as auth(E, F) &Int}
              let outer: {String: {String: auth(E, F) &Int}} = {"x": inner}
              let outerRef: auth(E) &{String: {String: auth(E, F) &Int}} =
                  &outer as auth(E) &{String: {String: auth(E, F) &Int}}

              // auth(E) ∩ auth(E, F) = auth(E)
              let ref: (&{String: auth(E) &Int})? = outerRef["x"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, nested container, partial intersection of inner references, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let inner: {String: auth(E, F) &Int} = {"a": &1 as auth(E, F) &Int}
              let outer: {String: {String: auth(E, F) &Int}} = {"x": inner}
              let outerRef: auth(E) &{String: {String: auth(E, F) &Int}} =
                  &outer as auth(E) &{String: {String: auth(E, F) &Int}}

              // auth(E) ∩ auth(E, F) = auth(E).
              // Cannot assign (&{String: auth(E) &Int})? to (&{String: auth(E, F) &Int})?.
              let ref: (&{String: auth(E, F) &Int})? = outerRef["x"]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("(&{String:auth(S.test.E,S.test.F)&Int})?"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("(&{String:auth(S.test.E)&Int})?"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("dictionary, nested reference, cascading intersection, all empty", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
              let dict: {String: auth(F) &[auth(E) &Int]} = {
                  "a": &inner as auth(F) &[auth(E) &Int]
              }
              let dictRef: auth(E) &{String: auth(F) &[auth(E) &Int]} =
                  &dict as auth(E) &{String: auth(F) &[auth(E) &Int]}

              // Top-level: auth(E) ∩ auth(F) = empty.
              // Cascades: empty ∩ auth(E) = empty.
              let ref: (&[&Int])? = dictRef["a"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, nested reference, cascading intersection, narrowing", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let inner: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
              let dict: {String: auth(E, F) &[auth(F, G) &Int]} = {
                  "a": &inner as auth(E, F) &[auth(F, G) &Int]
              }
              let dictRef: auth(E, F, G) &{String: auth(E, F) &[auth(F, G) &Int]} =
                  &dict as auth(E, F, G) &{String: auth(E, F) &[auth(F, G) &Int]}

              // Top-level: auth(E, F, G) ∩ auth(E, F) = auth(E, F).
              // Cascades: auth(E, F) ∩ auth(F, G) = auth(F).
              let ref: (auth(E, F) &[auth(F) &Int])? = dictRef["a"]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("dictionary, nested reference, cascading intersection, narrowing, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          fun test() {
              let inner: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
              let dict: {String: auth(E, F) &[auth(F, G) &Int]} = {
                  "a": &inner as auth(E, F) &[auth(F, G) &Int]
              }
              let dictRef: auth(E, F, G) &{String: auth(E, F) &[auth(F, G) &Int]} =
                  &dict as auth(E, F, G) &{String: auth(E, F) &[auth(F, G) &Int]}

              // Top-level: auth(E, F, G) ∩ auth(E, F) = auth(E, F).
              // Cascades: auth(E, F) ∩ auth(F, G) = auth(F).
              // Cannot assign (auth(E, F) &[auth(F) &Int])? to (auth(E, F) &[auth(F, G) &Int])?.
              let ref: (auth(E, F) &[auth(F, G) &Int])? = dictRef["a"]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("(auth(S.test.E,S.test.F)&[auth(S.test.F,S.test.G)&Int])?"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("(auth(S.test.E,S.test.F)&[auth(S.test.F)&Int])?"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("dictionary, nested reference, cascading intersection, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
              let dict: {String: auth(F) &[auth(E) &Int]} = {
                  "a": &inner as auth(F) &[auth(E) &Int]
              }
              let dictRef: auth(E) &{String: auth(F) &[auth(E) &Int]} =
                  &dict as auth(E) &{String: auth(F) &[auth(E) &Int]}

              // Cascading gives (&[&Int])?, not (&[auth(E) &Int])?.
              let ref: (&[auth(E) &Int])? = dictRef["a"]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("(&[auth(S.test.E)&Int])?"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("(&[&Int])?"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Composites: basic intersection

	t.Run("composite, unauth outer, auth inner", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          struct S {
              let x: auth(E) &Int
              init() {
                  self.x = &1 as auth(E) &Int
              }
          }

          fun test() {
              var s = S()
              let sRef: &S = &s as &S

              // Unauthorized ∩ auth(E) = unauthorized
              let ref: &Int = sRef.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, unauth outer, auth inner, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          struct S {
              let x: auth(E) &Int
              init() {
                  self.x = &1 as auth(E) &Int
              }
          }

          fun test() {
              var s = S()
              let sRef: &S = &s as &S

              // Unauthorized ∩ auth(E) = unauthorized.
              // Cannot assign &Int to auth(E) &Int.
              let ref: auth(E) &Int = sRef.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.E)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("composite, matching entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          struct S {
              let x: auth(E) &Int
              init() {
                  self.x = &1 as auth(E) &Int
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // auth(E) ∩ auth(E) = auth(E)
              let ref: auth(E) &Int = sRef.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, partial intersection", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          struct S {
              let x: auth(F, G) &Int
              init() {
                  self.x = &1 as auth(F, G) &Int
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E, F) &S =
                  &s as auth(E, F) &S

              // auth(E, F) ∩ auth(F, G) = auth(F)
              let ref: auth(F) &Int = sRef.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, partial intersection, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          struct S {
              let x: auth(F, G) &Int
              init() {
                  self.x = &1 as auth(F, G) &Int
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E, F) &S =
                  &s as auth(E, F) &S

              // auth(E, F) ∩ auth(F, G) = auth(F).
              // Cannot assign auth(F) &Int to auth(F, G) &Int.
              let ref: auth(F, G) &Int = sRef.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.F,S.test.G)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("auth(S.test.F)&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("composite, disjoint entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          struct S {
              let x: auth(F) &Int
              init() {
                  self.x = &1 as auth(F) &Int
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // auth(E) ∩ auth(F) = empty
              let ref: &Int = sRef.x
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, disjoint entitlements, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          struct S {
              let x: auth(F) &Int
              init() {
                  self.x = &1 as auth(F) &Int
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // auth(E) ∩ auth(F) = empty.
              // Cannot assign &Int to auth(F) &Int.
              let ref: auth(F) &Int = sRef.x
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.F)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Composites: recursive intersection

	t.Run("composite, nested container, unauth outer, inner references intersected", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          struct S {
              let items: [auth(E) &Int]
              init() {
                  self.items = [&1 as auth(E) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: &S = &s as &S

              // Unauthorized outer: inner auth(E) references are also intersected.
              // Unauthorized ∩ auth(E) = unauthorized.
              let ref: &[&Int] = sRef.items
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, nested container, unauth outer, inner references intersected, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          struct S {
              let items: [auth(E) &Int]
              init() {
                  self.items = [&1 as auth(E) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: &S = &s as &S

              // Inner auth(E) is stripped by unauthorized outer.
              // Cannot assign &[&Int] to &[auth(E) &Int].
              let ref: &[auth(E) &Int] = sRef.items
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("&[auth(S.test.E)&Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[&Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("composite, nested container, auth outer, inner references preserved", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          struct S {
              let items: [auth(E) &Int]
              init() {
                  self.items = [&1 as auth(E) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // auth(E) ∩ auth(E) = auth(E): inner references preserved.
              let ref: &[auth(E) &Int] = sRef.items
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, nested container, partial intersection of inner references", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          struct S {
              let items: [auth(E, F) &Int]
              init() {
                  self.items = [&1 as auth(E, F) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // auth(E) ∩ auth(E, F) = auth(E)
              let ref: &[auth(E) &Int] = sRef.items
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, nested container, partial intersection of inner references, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          struct S {
              let items: [auth(E, F) &Int]
              init() {
                  self.items = [&1 as auth(E, F) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // auth(E) ∩ auth(E, F) = auth(E).
              // Cannot assign &[auth(E) &Int] to &[auth(E, F) &Int].
              let ref: &[auth(E, F) &Int] = sRef.items
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("&[auth(S.test.E,S.test.F)&Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[auth(S.test.E)&Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("composite, nested reference, cascading intersection, all empty", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          struct S {
              let inner: auth(F) &[auth(E) &Int]
              init() {
                  let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
                  self.inner = &inner as auth(F) &[auth(E) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // Top-level: auth(E) ∩ auth(F) = empty.
              // Cascades: empty ∩ auth(E) = empty.
              let ref: &[&Int] = sRef.inner
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, nested reference, cascading intersection, narrowing", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          struct S {
              let inner: auth(E, F) &[auth(F, G) &Int]
              init() {
                  let inner: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
                  self.inner = &inner as auth(E, F) &[auth(F, G) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E, F, G) &S =
                  &s as auth(E, F, G) &S

              // Top-level: auth(E, F, G) ∩ auth(E, F) = auth(E, F).
              // Cascades: auth(E, F) ∩ auth(F, G) = auth(F).
              let ref: auth(E, F) &[auth(F) &Int] = sRef.inner
          }
        `)

		require.NoError(t, err)
	})

	t.Run("composite, nested reference, cascading intersection, narrowing, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F
          entitlement G

          struct S {
              let inner: auth(E, F) &[auth(F, G) &Int]
              init() {
                  let inner: [auth(F, G) &Int] = [&1 as auth(F, G) &Int]
                  self.inner = &inner as auth(E, F) &[auth(F, G) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E, F, G) &S =
                  &s as auth(E, F, G) &S

              // Top-level: auth(E, F, G) ∩ auth(E, F) = auth(E, F).
              // Cascades: auth(E, F) ∩ auth(F, G) = auth(F).
              // Cannot assign auth(E, F) &[auth(F) &Int] to auth(E, F) &[auth(F, G) &Int].
              let ref: auth(E, F) &[auth(F, G) &Int] = sRef.inner
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.E,S.test.F)&[auth(S.test.F,S.test.G)&Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("auth(S.test.E,S.test.F)&[auth(S.test.F)&Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("composite, nested reference, cascading intersection, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          struct S {
              let inner: auth(F) &[auth(E) &Int]
              init() {
                  let inner: [auth(E) &Int] = [&1 as auth(E) &Int]
                  self.inner = &inner as auth(F) &[auth(E) &Int]
              }
          }

          fun test() {
              var s = S()
              let sRef: auth(E) &S =
                  &s as auth(E) &S

              // Cascading gives &[&Int], not &[auth(E) &Int].
              let ref: &[auth(E) &Int] = sRef.inner
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("&[auth(S.test.E)&Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[&Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// For-loop

	t.Run("for-loop, auth outer, auth inner", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let array: [auth(E) &Int] = [&1 as auth(E) &Int]
              let arrayRef: auth(E) &[auth(E) &Int] =
                  &array as auth(E) &[auth(E) &Int]

              for ref in arrayRef {
                  // auth(E) ∩ auth(E) = auth(E)
                  let r: auth(E) &Int = ref
              }
          }
        `)

		require.NoError(t, err)
	})

	t.Run("for-loop, unauth outer, auth inner", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let array: [auth(E) &Int] = [&1 as auth(E) &Int]
              let arrayRef: &[auth(E) &Int] =
                  &array as &[auth(E) &Int]

              for ref in arrayRef {
                  // Unauthorized ∩ auth(E) = unauthorized
                  let r: &Int = ref
              }
          }
        `)

		require.NoError(t, err)
	})

	t.Run("for-loop, unauth outer, auth inner, escalation prevented", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
          entitlement E

          fun test() {
              let array: [auth(E) &Int] = [&1 as auth(E) &Int]
              let arrayRef: &[auth(E) &Int] =
                  &array as &[auth(E) &Int]

              for ref in arrayRef {
                  // Unauthorized ∩ auth(E) = unauthorized.
                  // Cannot assign &Int to auth(E) &Int.
                  let r: auth(E) &Int = ref
              }
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.E)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Disjunction intersection: the inner disjunction is preserved only
	// when the outer conjunction guarantees all of the disjunction's options.
	// Otherwise the intersection is conservatively unauthorized,
	// even in cases where preserving a disjunction would be sound
	// (see the NOTE on IntersectAccess).

	t.Run("array, conjunction outer not superset, disjunction inner, escalation prevented", func(t *testing.T) {
		t.Parallel()

		// auth(F) ∩ auth(E | F): the conjunction does not contain E, so the
		// disjunction (which might actually hold E) cannot be preserved.
		// Result is unauthorized.
		//
		// This is the entitlement escalation that motivated the stricter
		// disjunction intersection rules: an Insert-only reference widened to
		// auth(Insert | Remove) must not be cast back to auth(Remove) via a
		// nested container access with auth(Remove) outer.
		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          access(all) struct Victim {
              access(self) let arr: [Int]
              init() {
                  self.arr = [123]
              }
              access(all) fun getEOnlyRef(): auth(E) &[Int] {
                  return &self.arr as auth(E) &[Int]
              }
          }

          fun test() {
              let v = Victim()
              let eOnlyArrRef = v.getEOnlyRef()
              let disjunction = eOnlyArrRef as auth(E | F) &[Int]
              let wrapperArr: [auth(E | F) &[Int]] = [disjunction]
              let wrapperArrRef = &wrapperArr as auth(F) &[auth(E | F) &[Int]]

              // Without the stricter disjunction intersection rule, this would
              // grant F on an E-only reference.
              let fRef: auth(F) &[Int] = wrapperArrRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.F)&[Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("array, disjunction outer, disjunction inner, conservatively rejected", func(t *testing.T) {
		t.Parallel()

		// auth(E | F) ∩ auth(E | F): both sides are disjunctions,
		// so the result is unauthorized, even though the option sets are identical.
		// This is conservative, not an escalation fix:
		// preserving the disjunction would be sound here
		// (every possible holder of either side entails auth(E | F)),
		// but IntersectAccess deliberately rejects
		// all disjunction ∩ disjunction combinations.
		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let array: [auth(E | F) &Int] = [&1 as auth(E | F) &Int]
              let arrayRef = &array as auth(E | F) &[auth(E | F) &Int]

              let ref: auth(E | F) &Int = arrayRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.E|S.test.F)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("array, conjunction outer superset, disjunction inner preserved", func(t *testing.T) {
		t.Parallel()

		// auth(E, F) ∩ auth(E | F): the conjunction guarantees all of the
		// disjunction's options, so the disjunction passes through unchanged.
		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let array: [auth(E | F) &Int] = [&1 as auth(E | F) &Int]
              let arrayRef = &array as auth(E, F) &[auth(E | F) &Int]

              let ref: auth(E | F) &Int = arrayRef[0]
          }
        `)

		require.NoError(t, err)
	})

	t.Run("array, conjunction outer superset, disjunction inner preserved, no upgrade to conjunction", func(t *testing.T) {
		t.Parallel()

		// auth(E, F) ∩ auth(E | F) preserves the disjunction. The result
		// cannot be upgraded to auth(F) (the disjunction might only hold E).
		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let array: [auth(E | F) &Int] = [&1 as auth(E | F) &Int]
              let arrayRef = &array as auth(E, F) &[auth(E | F) &Int]

              let ref: auth(F) &Int = arrayRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.F)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("auth(S.test.E|S.test.F)&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("array, disjunction outer, conjunction inner subset, escalation prevented", func(t *testing.T) {
		t.Parallel()

		// auth(E | F) ∩ auth(E): the conjunction does not contain F, so the
		// disjunction outer cannot be preserved as the result (it might
		// actually hold F, which the conjunction does not have).
		// Result is unauthorized.
		// The previous behavior produced auth(E) here,
		// which exceeds what the outer auth(E | F) reference grants —
		// that is the escalation being prevented.
		// (auth(E | F) would have been a sound result,
		// but IntersectAccess is deliberately stricter.)
		_, err := ParseAndCheck(t, `
          entitlement E
          entitlement F

          fun test() {
              let array: [auth(E) &Int] = [&1 as auth(E) &Int]
              let arrayRef = &array as auth(E | F) &[auth(E) &Int]

              let ref: auth(E) &Int = arrayRef[0]
          }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(S.test.E)&Int"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&Int"),
			typeMismatchError.ActualType.ID(),
		)
	})
}

func TestInvalidCheckEntitlementEscalation(t *testing.T) {

	t.Parallel()

	// Each subtest exercises an array method that returns elements (or a copy
	// of the array) and verifies that when the method is invoked through an
	// auth(Insert) reference to a `[auth(Remove) &T; N]` or `[auth(Remove) &T]`,
	// the inner element references are intersected with the outer auth.
	// outer auth(Insert) ∩ inner auth(Remove) is empty, so the resulting
	// element type must be unauthorized: any call to a Remove-entitled member
	// on those elements must be rejected. Without this intersection, the
	// receiver's Insert-only outer auth would escalate to Remove on every
	// element extracted via the copy/return method.

	// `toVariableSized` copies a fixed-size array into a variable-sized array.
	t.Run("toVariableSized preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Insert) fun requiresInsert() {}
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim; 1]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getInsertOnlyRef(): auth(Insert) &[auth(Remove) &InnerVictim; 1] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let insertOnlyArrRef = ov.getInsertOnlyRef()

                insertOnlyArrRef.toVariableSized()[0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// `slice` returns a sub-range of a variable-sized array.
	t.Run("slice preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getInsertOnlyRef(): auth(Insert) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let insertOnlyArrRef = ov.getInsertOnlyRef()

                insertOnlyArrRef.slice(from: 0, upTo: 1)[0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// `concat` returns the concatenation of two arrays.
	t.Run("concat preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getInsertOnlyRef(): auth(Insert) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let insertOnlyArrRef = ov.getInsertOnlyRef()

                let other: [auth(Remove) &InnerVictim] = []
                insertOnlyArrRef.concat(other)[0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// `reverse` returns a reversed copy of the array.
	t.Run("reverse preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getInsertOnlyRef(): auth(Insert) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let insertOnlyArrRef = ov.getInsertOnlyRef()

                insertOnlyArrRef.reverse()[0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// `toConstantSized` copies a variable-sized array into a constant-sized
	// array (the user provides the target type parameter).
	t.Run("toConstantSized preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getInsertOnlyRef(): auth(Insert) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let insertOnlyArrRef = ov.getInsertOnlyRef()

                insertOnlyArrRef.toConstantSized<[&InnerVictim; 1]>()![0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// `remove` extracts a single element from a variable-sized array.
	// Note: the receiver must grant the Mutate or Remove entitlement for
	// `remove` to be callable; here we use auth(Mutate, Insert) so we can
	// call `remove` while still exercising a partial-overlap intersection
	// (auth(Mutate, Insert) ∩ auth(Remove) is empty, which strips the
	// inner reference auth).
	t.Run("remove preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getMutateOnlyRef(): auth(Mutate) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let mutateOnlyArrRef = ov.getMutateOnlyRef()

                mutateOnlyArrRef.remove(at: 0).requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// `removeFirst` extracts the first element of a variable-sized array.
	t.Run("removeFirst preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getMutateOnlyRef(): auth(Mutate) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let mutateOnlyArrRef = ov.getMutateOnlyRef()

                mutateOnlyArrRef.removeFirst().requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// `removeLast` extracts the last element of a variable-sized array.
	t.Run("removeLast preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getMutateOnlyRef(): auth(Mutate) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let mutateOnlyArrRef = ov.getMutateOnlyRef()

                mutateOnlyArrRef.removeLast().requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// Dictionary `remove` extracts a value from a dictionary by key.
	t.Run("dictionary remove preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let dict: {String: auth(Remove) &InnerVictim}

                init() {
                    self.iv = InnerVictim()
                    self.dict = {"a": &self.iv as auth(Remove) &InnerVictim}
                }

                access(all) fun getMutateOnlyRef(): auth(Mutate) &{String: auth(Remove) &InnerVictim} {
                    return &self.dict
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let mutateOnlyRef = ov.getMutateOnlyRef()

                mutateOnlyRef.remove(key: "a")!.requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// Dictionary `insert` returns the previous value at the given key.
	t.Run("dictionary insert preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let dict: {String: auth(Remove) &InnerVictim}

                init() {
                    self.iv = InnerVictim()
                    self.dict = {"a": &self.iv as auth(Remove) &InnerVictim}
                }

                access(all) fun getMutateOnlyRef(): auth(Mutate) &{String: auth(Remove) &InnerVictim} {
                    return &self.dict
                }
            }

            access(all) fun main(replacement: auth(Remove) &InnerVictim) {
                let ov = OuterVictim()
                let mutateOnlyRef = ov.getMutateOnlyRef()

                mutateOnlyRef.insert(key: "a", replacement)!.requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// The cascading rule must also apply when the method is invoked
	// via optional chaining on an optional reference:
	// ShouldReturnReference/MaybeReferenceType unwrap the optional,
	// so the outer reference's authorization caps the result's
	// inner element references just like for a non-optional receiver.
	t.Run("optional chaining preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim]

                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }

                access(all) fun getInsertOnlyRef(): auth(Insert) &[auth(Remove) &InnerVictim] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let optRef: auth(Insert) &[auth(Remove) &InnerVictim]? = ov.getInsertOnlyRef()

                optRef?.slice(from: 0, upTo: 1)![0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// The dictionary `values` field returns a copy of the values,
	// like the copy methods do for arrays.
	// The field-access cascading rule in visitMember (not the
	// container-method resolvers) must intersect the inner element
	// references with the outer reference's authorization,
	// closing the same escalation shape through the field path.
	t.Run("values field preserves disjoint inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Remove) fun requiresRemove() {}
            }

            access(all) struct OuterVictim {
                access(self) let iv: InnerVictim
                access(self) let dict: {String: auth(Remove) &InnerVictim}

                init() {
                    self.iv = InnerVictim()
                    self.dict = {"a": &self.iv as auth(Remove) &InnerVictim}
                }

                access(all) fun getInsertOnlyRef(): auth(Insert) &{String: auth(Remove) &InnerVictim} {
                    return &self.dict
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let insertOnlyRef = ov.getInsertOnlyRef()

                insertOnlyRef.values[0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

}

func TestCheckContainerMethodElementCascading(t *testing.T) {

	t.Parallel()

	// Each test exercises the four reference/non-reference combinations:
	//
	//   case 1: outer non-ref, inner non-ref (S)
	//   case 2: outer ref,     inner non-ref (S)        — diverges
	//   case 3: outer non-ref, inner ref (&S)
	//   case 4: outer ref,     inner ref (&S)           — auth intersected
	//
	// Public copy methods route their return element type through
	// GetDescendantTypeForAccess: case 2 wraps the non-reference element type
	// S in a reference (&S), because the receiver doesn't own the elements
	// when accessed through a reference.
	//
	// Entitled mutating/extracting methods (require Insert/Remove/Mutate
	// access) route their return value/element type through
	// intersectContainerElementReferences: case 2 preserves S, so resource
	// values can be transferred out via `<-`.
	//
	// S is an empty struct so that ShouldReturnReference's
	// ContainFieldsOrElements check returns true for it; otherwise case 2
	// would never wrap.

	t.Run("Public copy methods", func(t *testing.T) {

		t.Parallel()

		// case 2 wraps S to &S

		t.Run("array filter", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                let a1: [S] = [S()]
                let r1: [S] = a1.filter(view fun (_: S): Bool { return true })

                // case 2: outer ref wraps S to &S
                let a2: [S] = [S()]
                let ref2 = &a2 as &[S]
                let r2: [&S] = ref2.filter(view fun (_: &S): Bool { return true })

                // case 3
                let s3 = S()
                let a3: [&S] = [&s3 as &S]
                let r3: [&S] = a3.filter(view fun (_: &S): Bool { return true })

                // case 4: outer ref, inner ref already, auth intersected
                let s4 = S()
                let a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as &[&S]
                let r4: [&S] = ref4.filter(view fun (_: &S): Bool { return true })
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array map", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                let a1: [S] = [S()]
                let r1: [Int] = a1.map(view fun (_: S): Int { return 0 })

                // case 2
                let a2: [S] = [S()]
                let ref2 = &a2 as &[S]
                let r2: [Int] = ref2.map(view fun (_: &S): Int { return 0 })

                // case 3
                let s3 = S()
                let a3: [&S] = [&s3 as &S]
                let r3: [Int] = a3.map(view fun (_: &S): Int { return 0 })

                // case 4
                let s4 = S()
                let a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as &[&S]
                let r4: [Int] = ref4.map(view fun (_: &S): Int { return 0 })
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array slice", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                let a1: [S] = [S()]
                let r1: [S] = a1.slice(from: 0, upTo: 1)

                // case 2: S wrapped to &S
                let a2: [S] = [S()]
                let ref2 = &a2 as &[S]
                let r2: [&S] = ref2.slice(from: 0, upTo: 1)

                // case 3
                let s3 = S()
                let a3: [&S] = [&s3 as &S]
                let r3: [&S] = a3.slice(from: 0, upTo: 1)

                // case 4
                let s4 = S()
                let a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as &[&S]
                let r4: [&S] = ref4.slice(from: 0, upTo: 1)
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array concat", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                let a1: [S] = [S()]
                let other1: [S] = []
                let r1: [S] = a1.concat(other1)

                // case 2: return wraps to [&S]; the param stays at the declared type
                let a2: [S] = [S()]
                let ref2 = &a2 as &[S]
                let other2: [S] = []
                let r2: [&S] = ref2.concat(other2)

                // case 3
                let s3 = S()
                let a3: [&S] = [&s3 as &S]
                let other3: [&S] = []
                let r3: [&S] = a3.concat(other3)

                // case 4
                let s4 = S()
                let a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as &[&S]
                let other4: [&S] = []
                let r4: [&S] = ref4.concat(other4)
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array reverse", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                let a1: [S] = [S()]
                let r1: [S] = a1.reverse()

                // case 2
                let a2: [S] = [S()]
                let ref2 = &a2 as &[S]
                let r2: [&S] = ref2.reverse()

                // case 3
                let s3 = S()
                let a3: [&S] = [&s3 as &S]
                let r3: [&S] = a3.reverse()

                // case 4
                let s4 = S()
                let a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as &[&S]
                let r4: [&S] = ref4.reverse()
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array toVariableSized", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                let a1: [S; 1] = [S()]
                let r1: [S] = a1.toVariableSized()

                // case 2
                let a2: [S; 1] = [S()]
                let ref2 = &a2 as &[S; 1]
                let r2: [&S] = ref2.toVariableSized()

                // case 3
                let s3 = S()
                let a3: [&S; 1] = [&s3 as &S]
                let r3: [&S] = a3.toVariableSized()

                // case 4
                let s4 = S()
                let a4: [&S; 1] = [&s4 as &S]
                let ref4 = &a4 as &[&S; 1]
                let r4: [&S] = ref4.toVariableSized()
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array toConstantSized", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                let a1: [S] = [S()]
                let r1: [S; 1]? = a1.toConstantSized<[S; 1]>()

                // case 2: element wrapped to &S; the type argument must match
                let a2: [S] = [S()]
                let ref2 = &a2 as &[S]
                let r2: [&S; 1]? = ref2.toConstantSized<[&S; 1]>()

                // case 3
                let s3 = S()
                let a3: [&S] = [&s3 as &S]
                let r3: [&S; 1]? = a3.toConstantSized<[&S; 1]>()

                // case 4
                let s4 = S()
                let a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as &[&S]
                let r4: [&S; 1]? = ref4.toConstantSized<[&S; 1]>()
            }
        `)
			require.NoError(t, err)
		})

		// dictionary forEachKey: keys must be Hashable, and none of the built-in
		// Hashable types have ContainFieldsOrElements=true, so case 2's wrap
		// branch isn't reachable in practice. Test what is reachable: the
		// callback's key parameter is the declared key type (no cascading applies
		// in the wrap sense, but inner-reference intersection inside keys still
		// would if such keys existed).
		t.Run("dictionary forEachKey", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            fun cases() {
                // case 1
                let d1: {String: Int} = {"a": 1}
                d1.forEachKey(view fun (_: String): Bool { return true })

                // case 2: primitive key; no wrap because String has no fields/elements
                let d2: {String: Int} = {"a": 1}
                let ref2 = &d2 as &{String: Int}
                ref2.forEachKey(view fun (_: String): Bool { return true })
            }
        `)
			require.NoError(t, err)
		})

	})

	t.Run("Public copy methods, reference-carrying elements", func(t *testing.T) {

		t.Parallel()

		t.Run("array slice function-return element intersects inner auth", func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndCheck(t, `
                entitlement E
                struct S {}
                fun cases(f: fun(): auth(E) &S) {
                    let fns: [fun(): auth(E) &S] = [f]
                    let ref = &fns as auth(Mutate) &[fun(): &S]

                    let slice: fun(Int, Int): [fun(): &S] = ref.slice
                }
            `)
			require.NoError(t, err)
		})

		t.Run("array slice function-return element escalation prevented", func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndCheck(t, `
                entitlement E
                struct S {}
                fun cases(f: fun(): auth(E) &S) {
                    let fns: [fun(): auth(E) &S] = [f]
                    let ref = &fns as auth(Mutate) &[fun(): &S]

                    let slice: fun(Int, Int): [fun(): auth(E) &S] = ref.slice
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun(Int,Int):[fun():auth(S.test.E)&S.test.S]"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("view fun(Int,Int):[fun():&S.test.S]"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("array reverse function-return element escalation prevented", func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndCheck(t, `
                entitlement E
                struct S {}
                fun cases(f: fun(): auth(E) &S) {
                    let fns: [fun(): auth(E) &S] = [f]
                    let ref = &fns as auth(Mutate) &[fun(): &S]

                    let reverse: fun(): [fun(): auth(E) &S] = ref.reverse
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun():[fun():auth(S.test.E)&S.test.S]"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("view fun():[fun():&S.test.S]"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("array slice capability-borrow element escalation prevented", func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndCheck(t, `
                entitlement E
                struct S {}
                fun cases(cap: Capability<auth(E) &S>) {
                    let caps: [Capability<auth(E) &S>] = [cap]
                    let ref = &caps as auth(Mutate) &[Capability<&S>]

                    let slice: fun(Int, Int): [Capability<auth(E) &S>] = ref.slice
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun(Int,Int):[Capability<auth(S.test.E)&S.test.S>]"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("view fun(Int,Int):[Capability<&S.test.S>]"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("array slice function-parameter element escalation prevented", func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndCheck(t, `
                entitlement E
                struct S {}
                fun cases(f: fun(fun(auth(E) &S): Void): Void) {
                    let fns: [fun(fun(auth(E) &S): Void): Void] = [f]
                    let ref = &fns as auth(Mutate) &[fun(fun(&S): Void): Void]

                    let slice: fun(Int, Int): [fun(fun(auth(E) &S): Void): Void] = ref.slice
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun(Int,Int):[fun(fun(auth(S.test.E)&S.test.S):Void):Void]"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("view fun(Int,Int):[fun(fun(&S.test.S):Void):Void]"),
				typeMismatchError.ActualType.ID(),
			)
		})

	})

	t.Run("Entitled mutating/extracting methods", func(t *testing.T) {

		t.Parallel()

		// case 2 keeps S (no wrap)

		t.Run("array remove", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                var a1: [S] = [S()]
                let r1: S = a1.remove(at: 0)

                // case 2: S preserved, not wrapped
                var a2: [S] = [S()]
                let ref2 = &a2 as auth(Mutate) &[S]
                let r2: S = ref2.remove(at: 0)

                // case 3
                let s3 = S()
                var a3: [&S] = [&s3 as &S]
                let r3: &S = a3.remove(at: 0)

                // case 4
                let s4 = S()
                var a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as auth(Mutate) &[&S]
                let r4: &S = ref4.remove(at: 0)
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array removeFirst", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                var a1: [S] = [S()]
                let r1: S = a1.removeFirst()

                // case 2
                var a2: [S] = [S()]
                let ref2 = &a2 as auth(Mutate) &[S]
                let r2: S = ref2.removeFirst()

                // case 3
                let s3 = S()
                var a3: [&S] = [&s3 as &S]
                let r3: &S = a3.removeFirst()

                // case 4
                let s4 = S()
                var a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as auth(Mutate) &[&S]
                let r4: &S = ref4.removeFirst()
            }
        `)
			require.NoError(t, err)
		})

		t.Run("array removeLast", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                var a1: [S] = [S()]
                let r1: S = a1.removeLast()

                // case 2
                var a2: [S] = [S()]
                let ref2 = &a2 as auth(Mutate) &[S]
                let r2: S = ref2.removeLast()

                // case 3
                let s3 = S()
                var a3: [&S] = [&s3 as &S]
                let r3: &S = a3.removeLast()

                // case 4
                let s4 = S()
                var a4: [&S] = [&s4 as &S]
                let ref4 = &a4 as auth(Mutate) &[&S]
                let r4: &S = ref4.removeLast()
            }
        `)
			require.NoError(t, err)
		})

		t.Run("dictionary remove", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                var d1: {String: S} = {"a": S()}
                let r1: S? = d1.remove(key: "a")

                // case 2: V (S) stays S
                var d2: {String: S} = {"a": S()}
                let ref2 = &d2 as auth(Mutate) &{String: S}
                let r2: S? = ref2.remove(key: "a")

                // case 3
                let s3 = S()
                var d3: {String: &S} = {"a": &s3 as &S}
                let r3: (&S)? = d3.remove(key: "a")

                // case 4
                let s4 = S()
                var d4: {String: &S} = {"a": &s4 as &S}
                let ref4 = &d4 as auth(Mutate) &{String: &S}
                let r4: (&S)? = ref4.remove(key: "a")
            }
        `)
			require.NoError(t, err)
		})

		t.Run("dictionary insert", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
            struct S {}

            fun cases() {
                // case 1
                var d1: {String: S} = {}
                let r1: S? = d1.insert(key: "a", S())

                // case 2: previous value type S stays S
                var d2: {String: S} = {}
                let ref2 = &d2 as auth(Mutate) &{String: S}
                let r2: S? = ref2.insert(key: "a", S())

                // case 3
                let s3 = S()
                var d3: {String: &S} = {}
                let r3: (&S)? = d3.insert(key: "a", &s3 as &S)

                // case 4
                let s4 = S()
                var d4: {String: &S} = {}
                let ref4 = &d4 as auth(Mutate) &{String: &S}
                let r4: (&S)? = ref4.insert(key: "a", &s4 as &S)
            }
        `)
			require.NoError(t, err)
		})

		// Exercises the inner-reference intersection performed by
		// intersectContainerElementReferences when the value type contains
		// authorized references whose authorization is non-trivially
		// intersected with the outer reference's authorization. The cases
		// with `&S` above only cover the trivial unauth ∩ outer = unauth.

		t.Run("dictionary remove intersects inner auth", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    var d: {String: auth(E) &S} = {"a": &s as auth(E) &S}
                    let ref = &d as auth(Mutate) &{String: auth(E) &S}

                    // outer auth(Mutate) ∩ inner auth(E) = empty,
                    // so the returned reference is unauthorized.
                    let r: (&S)? = ref.remove(key: "a")
                }
            `)
			require.NoError(t, err)
		})

		t.Run("dictionary remove intersects inner auth, escalation prevented", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    var d: {String: auth(E) &S} = {"a": &s as auth(E) &S}
                    let ref = &d as auth(Mutate) &{String: auth(E) &S}

                    // Sema-cascaded return is (&S)?, not (auth(E) &S)?,
                    // so trying to bind to (auth(E) &S)? must fail.
                    let r: (auth(E) &S)? = ref.remove(key: "a")
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("(auth(S.test.E)&S.test.S)?"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("(&S.test.S)?"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("dictionary insert intersects inner auth", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    var d: {String: auth(E) &S} = {}
                    let ref = &d as auth(Mutate) &{String: auth(E) &S}

                    // outer auth(Mutate) ∩ inner auth(E) = empty,
                    // so the returned previous-value reference is unauthorized.
                    let r: (&S)? = ref.insert(key: "a", &s as auth(E) &S)
                }
            `)
			require.NoError(t, err)
		})

		t.Run("dictionary insert intersects inner auth, escalation prevented", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    var d: {String: auth(E) &S} = {}
                    let ref = &d as auth(Mutate) &{String: auth(E) &S}

                    let r: (auth(E) &S)? = ref.insert(key: "a", &s as auth(E) &S)
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("(auth(S.test.E)&S.test.S)?"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("(&S.test.S)?"),
				typeMismatchError.ActualType.ID(),
			)
		})

		// Same cases for array remove*: outer auth Mutate intersects with
		// inner element auth E, stripping to unauthorized.

		t.Run("array remove intersects inner auth", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    let refs: [auth(E) &S] = [&s as auth(E) &S]
                    let ref = &refs as auth(Mutate) &[auth(E) &S]

                    let r: &S = ref.remove(at: 0)
                }
            `)
			require.NoError(t, err)
		})

		t.Run("array remove intersects inner auth, escalation prevented", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    let refs: [auth(E) &S] = [&s as auth(E) &S]
                    let ref = &refs as auth(Mutate) &[auth(E) &S]

                    let r: auth(E) &S = ref.remove(at: 0)
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("auth(S.test.E)&S.test.S"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("&S.test.S"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("array removeFirst intersects inner auth", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    let refs: [auth(E) &S] = [&s as auth(E) &S]
                    let ref = &refs as auth(Mutate) &[auth(E) &S]

                    let r: &S = ref.removeFirst()
                }
			`)
			require.NoError(t, err)
		})

		t.Run("array removeLast intersects inner auth", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let s = S()
                    let refs: [auth(E) &S] = [&s as auth(E) &S]
                    let ref = &refs as auth(Mutate) &[auth(E) &S]

                    let r: &S = ref.removeLast()
                }
            `)
			require.NoError(t, err)
		})

		t.Run("array removeFirst capability borrow type intersects inner auth", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases(cap: Capability<auth(E) &S>) {
                    let caps: [Capability<auth(E) &S>] = [cap]
                    let ref = &caps as auth(Mutate) &[Capability<&S>]

                    let removeFirst: fun(): Capability<&S> = ref.removeFirst
                }
            `)
			require.NoError(t, err)
		})

		t.Run("array removeFirst capability borrow type escalation prevented", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases(cap: Capability<auth(E) &S>) {
                    let caps: [Capability<auth(E) &S>] = [cap]
                    let ref = &caps as auth(Mutate) &[Capability<&S>]

                    let removeFirst: fun(): Capability<auth(E) &S> = ref.removeFirst
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun():Capability<auth(S.test.E)&S.test.S>"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("fun():Capability<&S.test.S>"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("array removeFirst function element return type intersects inner auth", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases(f: fun(): auth(E) &S) {
                    let fns: [fun(): auth(E) &S] = [f]
                    let ref = &fns as auth(Mutate) &[fun(): &S]

                    let removeFirst: fun(): fun(): &S = ref.removeFirst
                }
            `)
			require.NoError(t, err)
		})

		t.Run("array removeFirst function element return type escalation prevented", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E
                struct S {}
                fun cases(f: fun(): auth(E) &S) {
                    let fns: [fun(): auth(E) &S] = [f]
                    let ref = &fns as auth(Mutate) &[fun(): &S]

                    let removeFirst: fun(): fun(): auth(E) &S = ref.removeFirst
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun():fun():auth(S.test.E)&S.test.S"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("fun():fun():&S.test.S"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("array removeFirst function element parameter type escalation prevented", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases(f: fun(fun(auth(E) &S): Void): Void) {
                    let fns: [fun(fun(auth(E) &S): Void): Void] = [f]
                    let ref = &fns as auth(Mutate) &[fun(fun(&S): Void): Void]

                    let removeFirst: fun(): fun(fun(auth(E) &S): Void): Void = ref.removeFirst
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun():fun(fun(auth(S.test.E)&S.test.S):Void):Void"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("fun():fun(fun(&S.test.S):Void):Void"),
				typeMismatchError.ActualType.ID(),
			)
		})

		t.Run("array removeFirst function element callback-parameter escalation prevented, local runner", func(t *testing.T) {
			t.Parallel()

			_, err := ParseAndCheck(t, `
                entitlement E

                struct S {}

                fun cases() {
                    let runner = fun(callback: fun(auth(E) &S): Void) {
                        callback(&S() as auth(E) &S)
                    }
                    let runners: [fun(fun(auth(E) &S): Void): Void] = [runner]
                    let ref = &runners as auth(Mutate) &[fun(fun(&S): Void): Void]

                    let removeFirst: fun(): fun(fun(auth(E) &S): Void): Void = ref.removeFirst
                }
            `)
			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)
			assert.Equal(t,
				common.TypeID("fun():fun(fun(auth(S.test.E)&S.test.S):Void):Void"),
				typeMismatchError.ExpectedType.ID(),
			)
			assert.Equal(t,
				common.TypeID("fun():fun(fun(&S.test.S):Void):Void"),
				typeMismatchError.ActualType.ID(),
			)
		})

	})

}

// TestCheckContainerIndexingElementCascading verifies that indexing a container
// through a reference caps the authorization of references nested inside the
// element type, for element types that report no fields or elements (function and
// capability values). This is the indexing counterpart to the copy-method
// cascading in TestCheckContainerMethodElementCascading, and — unlike the method
// case — it is directly observable at the checker level: the reference's declared
// element type carries the strong authorization, and indexing through the
// (here unauthorized) reference must intersect it away.
//
// This is the check-time defense that the runtime reproducer
// TestRuntimeEntitlementEscalationViaContainer relied on being absent: the
// escalation payload it used (`downCastArray[0][0]()...`) no longer type-checks,
// because indexing the array reference caps the extracted function's return
// authorization.
func TestCheckContainerIndexingElementCascading(t *testing.T) {

	t.Parallel()

	t.Run("function-return element intersects inner auth", func(t *testing.T) {
		t.Parallel()
		_, err := ParseAndCheck(t, `
            entitlement E
            struct S {}
            fun cases(fns: [fun(): auth(E) &S]) {
                let ref = &fns as &[fun(): auth(E) &S]

                let element: fun(): &S = ref[0]
            }
        `)
		require.NoError(t, err)
	})

	t.Run("function-return element escalation prevented", func(t *testing.T) {
		t.Parallel()
		_, err := ParseAndCheck(t, `
            entitlement E
            struct S {}
            fun cases(fns: [fun(): auth(E) &S]) {
                let ref = &fns as &[fun(): auth(E) &S]

                let element: fun(): auth(E) &S = ref[0]
            }
        `)
		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("fun():auth(S.test.E)&S.test.S"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("fun():&S.test.S"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Mirrors the "function returning nested reference" case of the runtime
	// reproducer TestRuntimeEntitlementEscalationViaContainer: the authorized
	// reference is nested inside the function's return array.
	t.Run("function-return nested reference element escalation prevented", func(t *testing.T) {
		t.Parallel()
		_, err := ParseAndCheck(t, `
            entitlement E
            struct S {}
            fun cases(fns: [fun(): [auth(E) &S]]) {
                let ref = &fns as &[fun(): [auth(E) &S]]

                let element: fun(): [auth(E) &S] = ref[0]
            }
        `)
		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("fun():[auth(S.test.E)&S.test.S]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("fun():[&S.test.S]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	t.Run("capability-borrow element escalation prevented", func(t *testing.T) {
		t.Parallel()
		_, err := ParseAndCheck(t, `
            entitlement E
            struct S {}
            fun cases(caps: [Capability<auth(E) &S>]) {
                let ref = &caps as &[Capability<auth(E) &S>]

                let element: Capability<auth(E) &S> = ref[0]
            }
        `)
		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("Capability<auth(S.test.E)&S.test.S>"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("Capability<&S.test.S>"),
			typeMismatchError.ActualType.ID(),
		)
	})

}

func TestCheckMappingAccessFieldType(t *testing.T) {

	t.Parallel()

	expectInvalid := func(t *testing.T, err error) {
		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[0])
	}

	expectInvalidAndInvalidReferenceToOptional := func(t *testing.T, err error) {
		errs := RequireCheckerErrors(t, err, 3)
		assert.IsType(t, &sema.InvalidReferenceToOptionalTypeError{}, errs[0])
		assert.IsType(t, &sema.InvalidMappingAccessMemberTypeError{}, errs[1])
		assert.IsType(t, &sema.InvalidReferenceToOptionalTypeError{}, errs[2])
	}

	test := func(t *testing.T, mapping, ty string, checkErr func(t *testing.T, err error)) {

		testName := fmt.Sprintf("%s, %s", mapping, ty)

		t.Run(testName, func(t *testing.T) {

			t.Parallel()

			_, err := ParseAndCheck(t,
				fmt.Sprintf(
					`
                      entitlement X
                      entitlement Y

                      entitlement mapping M {
                          X -> Y
                      }

                      struct S {
                          access(mapping %[1]s) var x: %[2]s

                          init(_ x: %[2]s) {
                              self.x = x
                          }
                      }

                      struct T {
                          let ref: &Int

                          init(_ ref: &Int) {
                              self.ref = ref
                          }
                      }
                    `,
					mapping,
					ty,
				),
			)
			checkErr(t, err)
		})
	}

	for _, mapping := range []string{"Identity", "M"} {
		// Primitive
		test(t, mapping, "Int", expectSuccess)
		test(t, mapping, "Int?", expectSuccess)
		// Reference to primitive
		test(t, mapping, "&Int", expectInvalid)
		test(t, mapping, "(&Int)?", expectInvalid)
		test(t, mapping, "&(Int?)", expectInvalidAndInvalidReferenceToOptional)

		// AnyStruct
		test(t, mapping, "AnyStruct", expectInvalid)
		test(t, mapping, "AnyStruct?", expectInvalid)
		// Reference to AnyStruct
		test(t, mapping, "&AnyStruct", expectInvalid)
		test(t, mapping, "(&AnyStruct)?", expectInvalid)
		test(t, mapping, "&(AnyStruct?)", expectInvalidAndInvalidReferenceToOptional)

		// Struct with reference field
		test(t, mapping, "T", expectSuccess)
		test(t, mapping, "T?", expectSuccess)
		// Reference to struct with reference field
		test(t, mapping, "&T", expectInvalid)
		test(t, mapping, "(&T)?", expectInvalid)
		test(t, mapping, "&(T?)", expectInvalidAndInvalidReferenceToOptional)

		// Array
		test(t, mapping, "[Int]", expectSuccess)
		test(t, mapping, "[&Int]", expectSuccess)
		test(t, mapping, "[AnyStruct]", expectSuccess)
		test(t, mapping, "[&AnyStruct]", expectSuccess)
		test(t, mapping, "[T]", expectSuccess)
		test(t, mapping, "[&T]", expectSuccess)
		// Optional array
		test(t, mapping, "[Int]?", expectSuccess)
		test(t, mapping, "[&Int]?", expectSuccess)
		test(t, mapping, "[AnyStruct]?", expectSuccess)
		test(t, mapping, "[&AnyStruct]?", expectSuccess)
		test(t, mapping, "[T]?", expectSuccess)
		test(t, mapping, "[&T]?", expectSuccess)
		// Array of optional
		test(t, mapping, "[Int?]", expectSuccess)
		test(t, mapping, "[&Int?]", expectSuccess)
		test(t, mapping, "[AnyStruct?]", expectSuccess)
		test(t, mapping, "[&AnyStruct?]", expectSuccess)
		test(t, mapping, "[T?]", expectSuccess)
		test(t, mapping, "[&T?]", expectSuccess)
		// Reference to array
		test(t, mapping, "&[Int]", expectInvalid)
		test(t, mapping, "&[&Int]", expectInvalid)
		test(t, mapping, "&[AnyStruct]", expectInvalid)
		test(t, mapping, "&[&AnyStruct]", expectInvalid)
		test(t, mapping, "&[T]", expectInvalid)
		test(t, mapping, "&[&T]", expectInvalid)
		// Optional reference to array
		test(t, mapping, "(&[Int])?", expectInvalid)
		test(t, mapping, "(&[&Int])?", expectInvalid)
		test(t, mapping, "(&[AnyStruct])?", expectInvalid)
		test(t, mapping, "(&[&AnyStruct])?", expectInvalid)
		test(t, mapping, "(&[T])?", expectInvalid)
		test(t, mapping, "(&[&T])?", expectInvalid)
		// Reference to optional array
		test(t, mapping, "&([Int]?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&([&Int]?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&([AnyStruct]?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&([&AnyStruct]?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&([T]?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&([&T]?)", expectInvalidAndInvalidReferenceToOptional)

		// Dictionary
		test(t, mapping, "{Int: Int}", expectSuccess)
		test(t, mapping, "{Int: &Int}", expectSuccess)
		test(t, mapping, "{Int: AnyStruct}", expectSuccess)
		test(t, mapping, "{Int: &AnyStruct}", expectSuccess)
		test(t, mapping, "{Int: T}", expectSuccess)
		test(t, mapping, "{Int: &T}", expectSuccess)
		// Optional dictionary
		test(t, mapping, "{Int: Int}?", expectSuccess)
		test(t, mapping, "{Int: &Int}?", expectSuccess)
		test(t, mapping, "{Int: AnyStruct}?", expectSuccess)
		test(t, mapping, "{Int: &AnyStruct}?", expectSuccess)
		test(t, mapping, "{Int: T}?", expectSuccess)
		test(t, mapping, "{Int: &T}?", expectSuccess)
		// Dictionary of optional
		test(t, mapping, "{Int: Int?}", expectSuccess)
		test(t, mapping, "{Int: &Int?}", expectSuccess)
		test(t, mapping, "{Int: AnyStruct?}", expectSuccess)
		test(t, mapping, "{Int: &AnyStruct?}", expectSuccess)
		test(t, mapping, "{Int: T?}", expectSuccess)
		test(t, mapping, "{Int: &T?}", expectSuccess)

		// Reference to dictionary
		test(t, mapping, "&{Int: Int}", expectInvalid)
		test(t, mapping, "&{Int: &Int}", expectInvalid)
		test(t, mapping, "&{Int: AnyStruct}", expectInvalid)
		test(t, mapping, "&{Int: &AnyStruct}", expectInvalid)
		test(t, mapping, "&{Int: T}", expectInvalid)
		test(t, mapping, "&{Int: &T}", expectInvalid)
		// Optional reference to dictionary
		test(t, mapping, "(&{Int: Int})?", expectInvalid)
		test(t, mapping, "(&{Int: &Int})?", expectInvalid)
		test(t, mapping, "(&{Int: AnyStruct})?", expectInvalid)
		test(t, mapping, "(&{Int: &AnyStruct})?", expectInvalid)
		test(t, mapping, "(&{Int: T})?", expectInvalid)
		test(t, mapping, "(&{Int: &T})?", expectInvalid)
		// Reference to optional dictionary
		test(t, mapping, "&({Int: Int}?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&({Int: &Int}?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&({Int: AnyStruct}?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&({Int: &AnyStruct}?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&({Int: T}?)", expectInvalidAndInvalidReferenceToOptional)
		test(t, mapping, "&({Int: &T}?)", expectInvalidAndInvalidReferenceToOptional)

		// Capability
		test(t, mapping, "Capability", expectSuccess)
		test(t, mapping, "Capability?", expectSuccess)
		// Reference to capability
		test(t, mapping, "&Capability", expectInvalid)
		test(t, mapping, "(&Capability)?", expectInvalid)
		test(t, mapping, "&(Capability?)", expectInvalidAndInvalidReferenceToOptional)

		// Function
		test(t, mapping, "fun()", expectSuccess)
		test(t, mapping, "fun()?", expectSuccess)
		// Reference to function
		test(t, mapping, "&fun()", expectInvalid)
		test(t, mapping, "(&fun())?", expectInvalid)
		test(t, mapping, "&(fun()?)", expectInvalidAndInvalidReferenceToOptional)
	}
}

func TestCheckEntitlementSetAccessIsNotMapping(t *testing.T) {
	t.Parallel()

	_, err := ParseAndCheck(t, `
      entitlement E

      struct S {
          access(E) var x: [Int]

          init() {
              self.x = [1]
          }
      }

      fun foo() {
          let s = S()
          let ref = &s as auth(E) &S
          let ref2: auth(E) &[Int] = ref.x
      }
    `)

	errs := RequireCheckerErrors(t, err, 1)

	assert.IsType(t, &sema.TypeMismatchError{}, errs[0])
}

func TestCheckInvalidDisjunctiveEntitlementsEscalation(t *testing.T) {
	t.Parallel()

	// An auth(Insert) reference is upcast to the disjunction auth(Insert | Remove),
	// then wrapped in an auth(Remove) &[auth(Insert | Remove) &[Int]] container.
	// Indexing must intersect the outer auth(Remove) with the disjunctive inner auth.
	// The safe intersection of a conjunction with a disjunction is the empty set
	// (the disjunction guarantees none of its members individually), so the result
	// must be `&[Int]`, not `auth(Remove) &[Int]`. Otherwise an Insert-only reference
	// could be escalated to Remove via container indexing.
	t.Run("disjunction outer of container escalates inner auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct Victim {
                access(self) let arr: [Int]
                init() {
                    self.arr = [123]
                }
                access(all) fun getInsertOnlyRef(): auth(Insert) &[Int]{
                    return &self.arr as auth(Insert) &[Int]
                }
            }

            access(all) fun main() {
                let v = Victim()
                let insertOnlyArrRef = v.getInsertOnlyRef()

                let disjunction = insertOnlyArrRef as auth (Insert|Remove) &[Int]
                let wrapperArr: [auth (Insert|Remove) &[Int]] = [disjunction]
                let wrapperArrRef = &wrapperArr as auth(Remove) &[auth (Insert|Remove) &[Int]]
                let removeRef: auth(Remove) &[Int] = wrapperArrRef[0]

                removeRef.remove(at: 0)
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)

		assert.Equal(t,
			common.TypeID("auth(Remove)&[Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// An auth(Insert) reference to a constant-sized array of auth(Remove) refs
	// is upcast to auth(Insert | Remove). Indexing the disjunctively-authorized
	// container must intersect the disjunction with the inner auth(Remove);
	// the safe intersection is empty, so the indexed element is unauthorized
	// and access to a Remove-entitled member must be rejected.
	t.Run("disjunction outer escalates fixed-size array element auth", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) struct InnerVictim {
                access(Insert) fun requiresInsert(): String {
                    return "requiresInsert called"
                }

                access(Remove) fun requiresRemove(): String {
                    return "requiresRemove called"
                }
            }

            access(all) struct OuterVictim {
                access(self) let iv : InnerVictim
                access(self) let arr: [auth(Remove) &InnerVictim; 1]
                init() {
                    self.iv = InnerVictim()
                    self.arr = [&self.iv as auth(Remove) &InnerVictim]
                }
                access(all) fun getInsertOnlyRef(): auth(Insert) &[auth(Remove) &InnerVictim; 1] {
                    return &self.arr
                }
            }

            access(all) fun main() {
                let ov = OuterVictim()
                let insertOnlyArrRef = ov.getInsertOnlyRef()

                let disjointRef: auth(Insert|Remove) &[auth(Remove) &InnerVictim; 1] = insertOnlyArrRef
                disjointRef[0].requiresRemove()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})
}

func TestEntitlementMapEmptyDisjunctImage(t *testing.T) {

	t.Parallel()

	// B is outside M's domain. auth(A | B) should collapse to
	// unauthorized because M(B) = {}.
	t.Run("empty disjunct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C

            entitlement mapping M {
                A -> C
            }

            resource Inner {
                access(C) fun secret(): Int {
                    return 42
                }
            }

            resource Holder {
                access(mapping M) let inner: @Inner
                init() {
                    self.inner <- create Inner()
                }
            }

            fun test(): Int {
                let holder <- create Holder()
                let holderRef = &holder as auth(B) &Holder

                let widened: auth(A | B) &Holder = holderRef
                let forged: auth(C) &Inner = widened.inner
                let r = forged.secret()

                destroy holder
                return r
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("auth(S.test.C)&S.test.Inner"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&S.test.Inner"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Widening happens implicitly at the call boundary.
	t.Run("widening via function parameter", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C

            entitlement mapping M {
                A -> C
            }

            resource Inner {
                access(C) fun secret(): Int {
                    return 42
                }
            }

            resource Holder {
                access(mapping M) let inner: @Inner
                init() {
                    self.inner <- create Inner()
                }
            }

            fun helper(_ ref: auth(A | B) &Holder): auth(C) &Inner {
                return ref.inner
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("auth(S.test.C)&S.test.Inner"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&S.test.Inner"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// M(A) = {C, D} (two arrows), M(B) = {} (empty). The honest answer
	// is "(C & D) OR nothing" = unauthorized. The empty-disjunct collapse
	// must take priority over the unrepresentable-output error.
	t.Run("multi-image AND empty disjunct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C
            entitlement D

            entitlement mapping M {
                A -> C
                A -> D
            }

            struct interface S {
                access(mapping M) let x: [Int]
            }

            fun foo(_ ref: auth(B) &{S}): auth(C) &[Int] {
                let widened: auth(A | B) &{S} = ref
                return widened.x
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("auth(S.test.C)&[Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// M(A) = {C, D}, input is auth(A | B) where B is also in the domain
	// with a single-element image. The unrepresentable error must still
	// fire (existing behavior preserved).
	t.Run("multi-image without empty disjunct", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C
            entitlement D
            entitlement E

            entitlement mapping M {
                A -> C
                A -> D
                B -> E
            }

            struct interface S {
                access(mapping M) let x: [Int]
            }

            fun foo(ref: auth(A | B) &{S}) {
                let x = ref.x
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		require.IsType(t, &sema.UnrepresentableEntitlementMapOutputError{}, errs[0])
	})

	// auth(B) alone cannot yield auth(C) because M(B) = {}.
	t.Run("without widening", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C

            entitlement mapping M {
                A -> C
            }

            struct interface S {
                access(mapping M) let x: [Int]
            }

            fun foo(ref: auth(B) &{S}): auth(C) &[Int] {
                return ref.x
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("auth(S.test.C)&[Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})

	// Conjunction where all entitlements are outside the domain.
	// The union of images is empty, so the result is unauthorized.
	t.Run("conjunction all out-of-domain", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement A
            entitlement B
            entitlement C
            entitlement D

            entitlement mapping M {
                A -> D
            }

            struct interface S {
                access(mapping M) let x: [Int]
            }

            fun foo(ref: auth(B, C) &{S}): auth(D) &[Int] {
                return ref.x
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("auth(S.test.D)&[Int]"),
			typeMismatchError.ExpectedType.ID(),
		)
		assert.Equal(t,
			common.TypeID("&[Int]"),
			typeMismatchError.ActualType.ID(),
		)
	})
}

func TestCheckMemberCapabilityAndFunctionAuthorizationCapping(t *testing.T) {

	t.Parallel()

	// A capability field read through an unauthorized reference
	// must not yield a capability that can be borrowed with the full authorization.
	t.Run("capability field, unauthorized outer reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(all) let c: Capability<auth(E) &T>
                init(c: Capability<auth(E) &T>) {
                    self.c = c
                }
            }

            fun test(ref: &S): Int {
                return ref.c.borrow()!.secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// A function field read through an unauthorized reference
	// must not yield a function returning a fully authorized reference.
	t.Run("function field, unauthorized outer reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(all) let f: fun(): auth(E) &T
                init(f: fun(): auth(E) &T) {
                    self.f = f
                }
            }

            fun test(ref: &S): Int {
                let g = ref.f
                return g().secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// The outer reference is authorized, but with an unrelated entitlement,
	// so the intersection is still empty.
	t.Run("capability field, disjoint outer authorization", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(all) let c: Capability<auth(E) &T>
                init(c: Capability<auth(E) &T>) {
                    self.c = c
                }
            }

            fun test(ref: auth(F) &S): Int {
                return ref.c.borrow()!.secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// A mapped-access field is capped by the outer reference's authorization too.
	t.Run("mapped function field, out-of-domain outer authorization", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                G -> E
            }

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(mapping M) let f: fun(): auth(E) &T
                init(f: fun(): auth(E) &T) {
                    self.f = f
                }
            }

            fun test(ref: auth(F) &S): Int {
                let g = ref.f
                return g().secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// A field with mapping access is capped with the *mapped* authorization,
	// not with the accessed reference's raw authorization.
	// `M` maps `G` to `E`, so reading the field through an `auth(G)` reference
	// grants `E`, and the nested `auth(E)` reference survives —
	// even though `G` and `E` are disjoint.
	t.Run("mapped function field, in-domain outer authorization", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement G

            entitlement mapping M {
                G -> E
            }

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(mapping M) let f: fun(): auth(E) &T
                init(f: fun(): auth(E) &T) {
                    self.f = f
                }
            }

            fun test(ref: auth(G) &S): Int {
                let g = ref.f
                return g().secret()
            }
        `)

		require.NoError(t, err)
	})

	// The same, for a mapped field that *is* wrapped in a reference.
	// This path capped with the raw authorization as well.
	t.Run("mapped array field, in-domain outer authorization", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement G

            entitlement mapping M {
                G -> E
            }

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(mapping M) let x: [auth(E) &T]
                init(x: [auth(E) &T]) {
                    self.x = x
                }
            }

            fun test(ref: auth(G) &S): Int {
                return ref.x[0].secret()
            }
        `)

		require.NoError(t, err)
	})

	// A mapped field whose mapped authorization does not cover the nested
	// reference is still capped.
	t.Run("mapped array field, mapped authorization too weak", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E
            entitlement F
            entitlement G

            entitlement mapping M {
                G -> F
            }

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(mapping M) let x: [auth(E) &T]
                init(x: [auth(E) &T]) {
                    self.x = x
                }
            }

            fun test(ref: auth(G) &S): Int {
                return ref.x[0].secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// The outer reference grants the very entitlement the nested reference carries,
	// so the intersection preserves it and the access is valid.
	t.Run("function field, matching outer authorization", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(all) let f: fun(): auth(E) &T
                init(f: fun(): auth(E) &T) {
                    self.f = f
                }
            }

            fun test(ref: auth(E) &S): Int {
                let g = ref.f
                return g().secret()
            }
        `)

		require.NoError(t, err)
	})

	// Owned access is unaffected: there is no outer reference to cap with.
	t.Run("function field, owned access", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(all) let f: fun(): auth(E) &T
                init(f: fun(): auth(E) &T) {
                    self.f = f
                }
            }

            fun test(s: S): Int {
                let g = s.f
                return g().secret()
            }
        `)

		require.NoError(t, err)
	})

	// An optional capability field: the outer reference is unwrapped
	// before the capping decision, so the cap applies through the optional too.
	t.Run("optional capability field, unauthorized outer reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(all) let c: Capability<auth(E) &T>?
                init(c: Capability<auth(E) &T>?) {
                    self.c = c
                }
            }

            fun test(ref: &S): Int {
                return ref.c!.borrow()!.secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// A function returning a capability:
	// the cap must reach references nested at any depth.
	t.Run("function field returning capability, unauthorized outer reference", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E

            struct T {
                access(E) fun secret(): Int {
                    return 42
                }
            }

            struct S {
                access(all) let f: fun(): Capability<auth(E) &T>
                init(f: fun(): Capability<auth(E) &T>) {
                    self.f = f
                }
            }

            fun test(ref: &S): Int {
                let g = ref.f
                return g().borrow()!.secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// A member that carries no references is unaffected.
	t.Run("function field without nested references", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            struct S {
                access(all) let f: fun(): Int
                init(f: fun(): Int) {
                    self.f = f
                }
            }

            fun test(ref: &S): Int {
                let g = ref.f
                return g()
            }
        `)

		require.NoError(t, err)
	})
}

func TestCheckLocationRestrictedMemberAuthorizationCapping(t *testing.T) {

	t.Parallel()

	// The authorization of the reference a member is read through
	// only gates members that code anywhere may read.
	// A member restricted to a location is gated by where the reading code is,
	// so capping the references nested in its type
	// would only restrict the declaring code itself.
	//
	// This is the shape FlowTransactionScheduler uses: an `access(contract)`
	// capability field, read through an unauthorized reference to the
	// containing resource, by the declaring contract itself.

	test := func(t *testing.T, fieldAccess string, referenceType string) error {
		t.Helper()

		_, err := ParseAndCheck(t, `
            access(all) contract C {
                access(all) entitlement E
                access(all) entitlement Other

                access(all) resource interface H {
                    access(E) fun secret(): Int
                }

                access(all) resource Box {
                    `+fieldAccess+` let handler: Capability<auth(E) &{H}>
                    init(handler: Capability<auth(E) &{H}>) {
                        self.handler = handler
                    }
                }

                access(all) fun read(ref: `+referenceType+`): Int {
                    return ref.handler.borrow()!.secret()
                }
            }
        `)
		return err
	}

	t.Run("access(contract)", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, test(t, "access(contract)", "&Box"))
	})

	t.Run("access(account)", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, test(t, "access(account)", "&Box"))
	})

	// Publicly readable members stay capped:
	// code anywhere may hold a reference to the container.
	t.Run("access(all)", func(t *testing.T) {
		t.Parallel()
		errs := RequireCheckerErrors(t, test(t, "access(all)", "&Box"), 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// An entitlement-gated member stays capped as well.
	// The reference carries the entitlement the field requires,
	// so the field itself is readable and only the cap is under test.
	t.Run("entitlement-based access", func(t *testing.T) {
		t.Parallel()
		errs := RequireCheckerErrors(t, test(t, "access(Other)", "auth(Other) &Box"), 1)
		var invalidAccessError *sema.InvalidAccessError
		require.ErrorAs(t, errs[0], &invalidAccessError)
		assert.Equal(t, "secret", invalidAccessError.Name)
	})

	// An unspecified access modifier is publicly readable
	// unless the access check mode is restricted, so it stays capped.
	t.Run("unspecified", func(t *testing.T) {
		t.Parallel()
		errs := RequireCheckerErrors(t, test(t, "", "&Box"), 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})
}

func TestCheckFunctionParameterAuthorizationVariance(t *testing.T) {

	t.Parallel()

	const declarations = `
        entitlement E
        entitlement F

        struct T {
            access(E) fun secret(): Int {
                return 42
            }
        }
    `

	// A reference in a parameter position is supplied by the reader,
	// not obtained by it, so its authorization must be left as declared.
	// Capping it would let an under-entitled reference be passed
	// to a function that requires an entitled one.
	t.Run("field of function type with entitled parameter", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, declarations+`
            struct S {
                access(all) let f: fun(auth(E) &T): Int
                init(f: fun(auth(E) &T): Int) {
                    self.f = f
                }
            }

            fun test(ref: &S, t: T): Int {
                let g = ref.f
                let unauthorized: &T = &t
                return g(unauthorized)
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("auth(S.test.E)&S.test.T"),
			typeMismatchError.ExpectedType.ID(),
		)
	})

	// The same, through an array element rather than a member.
	t.Run("array element of function type with entitled parameter", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, declarations+`
            fun test(f: fun(auth(E) &T): Int, t: T): Int {
                let fns: [fun(auth(E) &T): Int] = [f]
                let ref = &fns as &[fun(auth(E) &T): Int]
                let g = ref[0]
                let unauthorized: &T = &t
                return g(unauthorized)
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("auth(S.test.E)&S.test.T"),
			typeMismatchError.ExpectedType.ID(),
		)
	})

	// Passing a properly entitled reference remains valid:
	// the parameter's declared authorization is preserved, not widened.
	t.Run("entitled parameter accepts an entitled argument", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, declarations+`
            struct S {
                access(all) let f: fun(auth(E) &T): Int
                init(f: fun(auth(E) &T): Int) {
                    self.f = f
                }
            }

            fun test(ref: &S, t: T): Int {
                let g = ref.f
                let entitled = &t as auth(E) &T
                return g(entitled)
            }
        `)

		require.NoError(t, err)
	})

	// The parameter of a parameter is covariant again:
	// the reader's callback receives the reference,
	// so its authorization must still be capped.
	t.Run("field of function type with entitled callback parameter", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, declarations+`
            struct S {
                access(all) let f: fun(fun(auth(E) &T): Void): Void
                init(f: fun(fun(auth(E) &T): Void): Void) {
                    self.f = f
                }
            }

            fun test(ref: &S) {
                let g = ref.f
                g(fun(inner: auth(E) &T) {
                    inner.secret()
                })
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("fun(&S.test.T):Void"),
			typeMismatchError.ExpectedType.ID(),
		)
	})

	// A return type is covariant, and is still capped.
	t.Run("field of function type with entitled return type", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, declarations+`
            struct S {
                access(all) let f: fun(): auth(E) &T
                init(f: fun(): auth(E) &T) {
                    self.f = f
                }
            }

            fun test(ref: auth(F) &S): Int {
                let g = ref.f
                return g().secret()
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		assert.IsType(t, &sema.InvalidAccessError{}, errs[0])
	})

	// A reference nested inside a parameter, but still in a contravariant position,
	// is also left as declared.
	t.Run("entitled reference nested in a parameter", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, declarations+`
            struct S {
                access(all) let f: fun([auth(E) &T]): Int
                init(f: fun([auth(E) &T]): Int) {
                    self.f = f
                }
            }

            fun test(ref: &S, t: T): Int {
                let g = ref.f
                let unauthorized: [&T] = [&t as &T]
                return g(unauthorized)
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)
		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			common.TypeID("[auth(S.test.E)&S.test.T]"),
			typeMismatchError.ExpectedType.ID(),
		)
	})
}

func TestCheckFunctionParameterAuthorizationVarianceNesting(t *testing.T) {

	t.Parallel()

	// Variance flips at every function parameter, and only there:
	// a return type, and a container, pass the position through unchanged.
	// So whether a nested reference is capped is the parity of the number of
	// *parameter* positions it sits under, not of its total nesting depth.
	//
	// Each case declares a field of the given type, reads it through an
	// unauthorized reference, and pins the resulting type exactly.

	type testCase struct {
		// parameterDepth is how many parameter positions the `auth(E) &T`
		// reference sits under. Even means covariant, and capped.
		parameterDepth int
		declaredType   string
		resultingType  string
	}

	testCases := []testCase{
		// Alternating parameter nesting, to pin that the flip keeps alternating
		// rather than happening only once.
		{
			parameterDepth: 0,
			declaredType:   "fun(): auth(E) &T",
			resultingType:  "fun():&S.test.T",
		},
		{
			parameterDepth: 1,
			declaredType:   "fun(auth(E) &T): Int",
			resultingType:  "fun(auth(S.test.E)&S.test.T):Int",
		},
		{
			parameterDepth: 2,
			declaredType:   "fun(fun(auth(E) &T): Int): Int",
			resultingType:  "fun(fun(&S.test.T):Int):Int",
		},
		{
			parameterDepth: 3,
			declaredType:   "fun(fun(fun(auth(E) &T): Int): Int): Int",
			resultingType:  "fun(fun(fun(auth(S.test.E)&S.test.T):Int):Int):Int",
		},
		{
			parameterDepth: 4,
			declaredType:   "fun(fun(fun(fun(auth(E) &T): Int): Int): Int): Int",
			resultingType:  "fun(fun(fun(fun(&S.test.T):Int):Int):Int):Int",
		},

		// Mixed parameter and return positions, to pin that only parameters flip.
		{
			parameterDepth: 1,
			declaredType:   "fun(fun(): auth(E) &T): Int",
			resultingType:  "fun(fun():auth(S.test.E)&S.test.T):Int",
		},
		{
			parameterDepth: 1,
			declaredType:   "fun(): fun(auth(E) &T): Int",
			resultingType:  "fun():fun(auth(S.test.E)&S.test.T):Int",
		},
		{
			parameterDepth: 0,
			declaredType:   "fun(): fun(): auth(E) &T",
			resultingType:  "fun():fun():&S.test.T",
		},
		{
			parameterDepth: 2,
			declaredType:   "fun(fun(fun(): auth(E) &T): Int): Int",
			resultingType:  "fun(fun(fun():&S.test.T):Int):Int",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.declaredType, func(t *testing.T) {
			t.Parallel()

			// The `Bool` annotation always mismatches,
			// so the error reports the resulting type.
			_, err := ParseAndCheck(t, `
                entitlement E

                struct T {
                    access(E) fun secret(): Int {
                        return 42
                    }
                }

                struct S {
                    access(all) let f: `+testCase.declaredType+`
                    init(f: `+testCase.declaredType+`) {
                        self.f = f
                    }
                }

                fun test(ref: &S) {
                    let x: Bool = ref.f
                }
            `)

			errs := RequireCheckerErrors(t, err, 1)
			var typeMismatchError *sema.TypeMismatchError
			require.ErrorAs(t, errs[0], &typeMismatchError)

			assert.Equal(t,
				common.TypeID(testCase.resultingType),
				typeMismatchError.ActualType.ID(),
			)

			// Cross-check the parity rule the cases are chosen to demonstrate.
			capped := testCase.parameterDepth%2 == 0
			assert.Equal(t,
				capped,
				!strings.Contains(testCase.resultingType, "auth("),
				"parameter depth %d should%s be capped",
				testCase.parameterDepth,
				map[bool]string{true: "", false: " not"}[capped],
			)
		})
	}
}

func TestCheckEntitlementMappingIncludeDeclarationOrder(t *testing.T) {

	t.Parallel()

	t.Run("mapping declared after use", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E0
            entitlement E1

            struct S {
                access(E1) fun f1(): Int { return 1 }
            }

            struct MBox {
                access(mapping M) let s: S
                init() { self.s = S() }
            }

            fun foo(r: auth(E0) &MBox): auth(E1) &S {
                return r.s
            }

            fun bar(r: auth(E0) &MBox): Int {
                return r.s.f1()
            }

            entitlement mapping N {
                E0 -> E1
            }

            entitlement mapping M {
                include N
            }
        `)

		require.NoError(t, err)
	})

	t.Run("uses before and after mapping declaration", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E0
            entitlement E1

            struct S {}

            struct MBox {
                access(mapping M) let s: S
                init() { self.s = S() }
            }

            fun before(r: auth(E0) &MBox): auth(E1) &S {
                return r.s
            }

            entitlement mapping N {
                E0 -> E1
            }

            entitlement mapping M {
                include N
            }

            fun after(r: auth(E0) &MBox): auth(E1) &S {
                return r.s
            }
        `)

		require.NoError(t, err)
	})

	t.Run("identity included, mapping declared after use", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E1

            struct S {}

            struct MBox {
                access(mapping M) let s: S
                init() { self.s = S() }
            }

            fun foo(r: auth(E1) &MBox): auth(E1) &S {
                return r.s
            }

            entitlement mapping M {
                include Identity
            }
        `)

		require.NoError(t, err)
	})

	t.Run("nested in contract, used by contract function", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) contract C {

                access(all) entitlement E0
                access(all) entitlement E1

                access(all) entitlement mapping N {
                    E0 -> E1
                }

                access(all) entitlement mapping M {
                    include N
                }

                access(all) struct S {}

                access(all) struct MBox {
                    access(mapping M) let s: S
                    init() { self.s = S() }
                }

                access(all) fun foo(r: auth(E0) &MBox): auth(E1) &S {
                    return r.s
                }
            }
        `)

		require.NoError(t, err)
	})

	t.Run("nested in contract interface, used by interface function", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            access(all) contract interface CI {

                access(all) entitlement E0
                access(all) entitlement E1

                access(all) entitlement mapping N {
                    E0 -> E1
                }

                access(all) entitlement mapping M {
                    include N
                }

                access(all) struct interface SI {}

                access(all) struct interface MBoxI {
                    access(mapping M) let s: {SI}
                }

                access(all) fun foo(r: auth(E0) &{MBoxI}): auth(E1) &{SI} {
                    return r.s
                }
            }
        `)

		require.NoError(t, err)
	})

	t.Run("still only grants the mapped entitlements", func(t *testing.T) {
		t.Parallel()

		_, err := ParseAndCheck(t, `
            entitlement E0
            entitlement E1
            entitlement E2

            struct S {}

            struct MBox {
                access(mapping M) let s: S
                init() { self.s = S() }
            }

            fun foo(r: auth(E0) &MBox): auth(E1, E2) &S {
                return r.s
            }

            entitlement mapping N {
                E0 -> E1
            }

            entitlement mapping M {
                include N
            }
        `)

		errs := RequireCheckerErrors(t, err, 1)

		var typeMismatchError *sema.TypeMismatchError
		require.ErrorAs(t, errs[0], &typeMismatchError)
		assert.Equal(t,
			"auth(E1) &S",
			typeMismatchError.ActualType.String(),
		)
	})
}
