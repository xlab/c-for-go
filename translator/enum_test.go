package translator

import (
	"math"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"modernc.org/cc/v4"
)

func newEnumTestTranslator(t *testing.T, code string, enumRule ConstRule, longIs64Bit bool) *Translator {
	t.Helper()
	config, err := cc.NewConfig(runtime.GOOS, runtime.GOARCH)
	require.NoError(t, err)
	sources := []cc.Source{
		{Name: "<builtin>", Value: "typedef unsigned size_t; int __predefined_declarator;"},
		{Name: "test.h", Value: code},
	}
	ast, err := cc.Translate(config, sources)
	require.NoError(t, err)

	tr, err := New(&Config{
		ConstRules: ConstRules{
			ConstEnum: enumRule,
		},
		Rules: Rules{
			TargetGlobal: {{Action: ActionAccept, From: ".*"}},
		},
		LongIs64Bit: longIs64Bit,
	})
	require.NoError(t, err)
	tr.Learn(ast)
	return tr
}

func findEnumTypedef(t *testing.T, tr *Translator, name string) *CEnumSpec {
	t.Helper()
	for _, d := range tr.Typedefs() {
		if d.Name == name {
			spec, ok := d.Spec.(*CEnumSpec)
			require.True(t, ok, "expected *CEnumSpec for %s", name)
			return spec
		}
	}
	t.Fatalf("enum typedef %s not found", name)
	return nil
}

func TestPromoteTypeBoundaries(t *testing.T) {
	tests := []struct {
		name     string
		values   []Value
		wantGo   string
		wantSpec CTypeSpec
	}{
		{
			name:     "small non-negative stays int32",
			values:   []Value{cc.Int64Value(0), cc.Int64Value(1), cc.Int64Value(2)},
			wantGo:   "int32",
			wantSpec: CTypeSpec{Base: "int"},
		},
		{
			name:     "full int32 range stays int32",
			values:   []Value{cc.Int64Value(math.MinInt32), cc.Int64Value(0), cc.Int64Value(math.MaxInt32)},
			wantGo:   "int32",
			wantSpec: CTypeSpec{Base: "int"},
		},
		{
			name:     "0x80000000 promotes to uint32",
			values:   []Value{cc.Int64Value(0), cc.UInt64Value(0x80000000)},
			wantGo:   "uint32",
			wantSpec: CTypeSpec{Base: "int", Unsigned: true},
		},
		{
			name:     "0xFFFFFFFF promotes to uint32",
			values:   []Value{cc.Int64Value(0), cc.Int64Value(1), cc.UInt64Value(0xFFFFFFFF)},
			wantGo:   "uint32",
			wantSpec: CTypeSpec{Base: "int", Unsigned: true},
		},
		{
			name:     "negative then 0xFFFFFFFF promotes to int64",
			values:   []Value{cc.Int64Value(-1), cc.UInt64Value(0xFFFFFFFF)},
			wantGo:   "int64",
			wantSpec: CTypeSpec{Base: "long", Long: true},
		},
		{
			name:     "0xFFFFFFFF then negative promotes to int64",
			values:   []Value{cc.UInt64Value(0xFFFFFFFF), cc.Int64Value(-1)},
			wantGo:   "int64",
			wantSpec: CTypeSpec{Base: "long", Long: true},
		},
		{
			name:     "below MinInt32 promotes to int64",
			values:   []Value{cc.Int64Value(math.MinInt32 - 1), cc.Int64Value(0)},
			wantGo:   "int64",
			wantSpec: CTypeSpec{Base: "long", Long: true},
		},
		{
			name:     "above MaxUint32 within int64 promotes to int64",
			values:   []Value{cc.Int64Value(0), cc.UInt64Value(math.MaxUint32 + 1)},
			wantGo:   "int64",
			wantSpec: CTypeSpec{Base: "long", Long: true},
		},
		{
			name:     "negative plus MaxInt64 promotes to int64",
			values:   []Value{cc.Int64Value(-1), cc.Int64Value(math.MaxInt64)},
			wantGo:   "int64",
			wantSpec: CTypeSpec{Base: "long", Long: true},
		},
		{
			name:     "MinInt64 plus MaxInt64 promotes to int64",
			values:   []Value{cc.Int64Value(math.MinInt64), cc.Int64Value(math.MaxInt64)},
			wantGo:   "int64",
			wantSpec: CTypeSpec{Base: "long", Long: true},
		},
		{
			name:     "above MaxInt64 promotes to uint64",
			values:   []Value{cc.Int64Value(0), cc.UInt64Value(uint64(math.MaxInt64) + 1)},
			wantGo:   "uint64",
			wantSpec: CTypeSpec{Base: "long", Long: true, Unsigned: true},
		},
		{
			name:     "MaxUint64 promotes to uint64",
			values:   []Value{cc.Int64Value(0), cc.UInt64Value(math.MaxUint64)},
			wantGo:   "uint64",
			wantSpec: CTypeSpec{Base: "long", Long: true, Unsigned: true},
		},
		{
			name:     "unknown value after promotion keeps promoted type",
			values:   []Value{cc.UInt64Value(0xFFFFFFFF), cc.Unknown},
			wantGo:   "uint32",
			wantSpec: CTypeSpec{Base: "int", Unsigned: true},
		},
	}

	for _, longIs64Bit := range []bool{false, true} {
		tr, err := New(&Config{LongIs64Bit: longIs64Bit})
		require.NoError(t, err)
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				spec := &CEnumSpec{}
				for _, v := range tc.values {
					spec.PromoteType(v)
				}
				assert.Equal(t, tc.wantSpec, spec.Type)
				assert.Equal(t, tc.wantGo, tr.TranslateSpec(&spec.Type).String())
			})
		}
	}
}

func TestEnumTypePromotionFromC(t *testing.T) {
	code := `
typedef enum {
	SMALL_ZERO = 0,
	SMALL_ONE = 1,
} small_enum_t;

typedef enum {
	SIGNED_NEG = -1,
	SIGNED_ZERO = 0,
	SIGNED_MAX = 0x7FFFFFFF,
} signed32_enum_t;

typedef enum {
	STATUS_INIT = 0,
	STATUS_STARTED = 1,
	STATUS_RUNNING = 2,
	STATUS_FAILED = 0xFFFFFFFF,
} example_status_t;

typedef enum {
	MIXED_NEG = -1,
	MIXED_LARGE = 0xFFFFFFFF,
} mixed_enum_t;

typedef enum {
	MIXED_REV_LARGE = 0xFFFFFFFF,
	MIXED_REV_NEG = -1,
} mixed_rev_enum_t;

typedef enum {
	BIG64_ZERO = 0,
	BIG64_VAL = 0x100000000ULL,
} big64_enum_t;

typedef enum {
	NEG64_VAL = -0x100000000LL,
	NEG64_ZERO = 0,
} neg64_enum_t;

typedef enum {
	U64_ZERO = 0,
	U64_BIT63 = 1ULL << 63,
	U64_MAX = 0xFFFFFFFFFFFFFFFFULL,
} u64_enum_t;

typedef enum {
	INC32_MAX = 0x7FFFFFFF,
	INC32_OVER,
} inc32_enum_t;

typedef enum {
	INC64_MAX = 0xFFFFFFFF,
	INC64_OVER,
} inc64_enum_t;
`
	expectedTypes := map[string]string{
		"small_enum_t":     "int32",
		"signed32_enum_t":  "int32",
		"example_status_t": "uint32",
		"mixed_enum_t":     "int64",
		"mixed_rev_enum_t": "int64",
		"big64_enum_t":     "int64",
		"neg64_enum_t":     "int64",
		"u64_enum_t":       "uint64",
		"inc32_enum_t":     "uint32",
		"inc64_enum_t":     "int64",
	}

	for _, rule := range []ConstRule{ConstEval, ConstExpand, ConstCGOAlias} {
		for _, longIs64 := range []bool{false, true} {
			tr := newEnumTestTranslator(t, code, rule, longIs64)
			for name, wantGo := range expectedTypes {
				spec := findEnumTypedef(t, tr, name)
				gotGo := tr.TranslateSpec(&spec.Type).String()
				assert.Equal(t, wantGo, gotGo, "rule=%s longIs64=%v enum=%s", rule, longIs64, name)
			}
		}
	}
}

func TestEnumExpandExpressions(t *testing.T) {
	code := `
typedef enum {
	EXP_HEX = 0xFFFFFFFF,
	EXP_HEX_UPPER = 0XFFFFFFFF,
	EXP_HEX_U = 0xFFFFFFFFU,
	EXP_SHIFT_U = 1U << 31,
	EXP_OR = EXP_HEX_U | EXP_SHIFT_U,
	EXP_BITNOT_U = ~0U,
	EXP_CAST = (unsigned int)-1,
} expand_u32_t;

typedef enum {
	EXP_SHIFT_S31 = 1 << 31,
	EXP_BITNOT_S = ~0,
} expand_s32_t;

typedef enum {
	EXP_SHIFT_ULL = 1ULL << 32,
	EXP_HEX_LL = 0x100000000LL,
} expand_s64_t;

typedef enum {
	EXP_BITNOT_ULL = ~0ULL,
	EXP_SHIFT_63 = 1ULL << 63,
} expand_u64_t;
`
	tr := newEnumTestTranslator(t, code, ConstExpand, true)

	u32 := findEnumTypedef(t, tr, "expand_u32_t")
	assert.Equal(t, "uint32", tr.TranslateSpec(&u32.Type).String())
	u32ByName := make(map[string]*CDecl)
	for _, m := range u32.Members {
		u32ByName[m.Name] = m
	}
	assert.Equal(t, "0xFFFFFFFF", u32ByName["EXP_HEX"].Expression)
	assert.Equal(t, "0XFFFFFFFF", u32ByName["EXP_HEX_UPPER"].Expression)
	assert.Equal(t, "0xFFFFFFFF", u32ByName["EXP_HEX_U"].Expression)
	assert.Equal(t, "1 << 31", u32ByName["EXP_SHIFT_U"].Expression)
	assert.Equal(t, "EXP_HEX_U | EXP_SHIFT_U", u32ByName["EXP_OR"].Expression)
	// ~0U and (unsigned int)-1 cannot be faithfully expanded as untyped Go expressions,
	// so they fall back to their evaluated C values.
	assert.Empty(t, u32ByName["EXP_BITNOT_U"].Expression)
	assert.Equal(t, cc.UInt64Value(0xFFFFFFFF), u32ByName["EXP_BITNOT_U"].Value)
	assert.Empty(t, u32ByName["EXP_CAST"].Expression)
	assert.Equal(t, cc.UInt64Value(0xFFFFFFFF), u32ByName["EXP_CAST"].Value)

	s32 := findEnumTypedef(t, tr, "expand_s32_t")
	assert.Equal(t, "int32", tr.TranslateSpec(&s32.Type).String())
	s32ByName := make(map[string]*CDecl)
	for _, m := range s32.Members {
		s32ByName[m.Name] = m
	}
	// 1 << 31 overflows signed 32-bit in C (-2147483648), while Go untyped 1 << 31 is +2147483648.
	assert.Empty(t, s32ByName["EXP_SHIFT_S31"].Expression)
	assert.Equal(t, cc.Int64Value(-2147483648), s32ByName["EXP_SHIFT_S31"].Value)
	assert.Equal(t, "^ 0", s32ByName["EXP_BITNOT_S"].Expression)

	s64 := findEnumTypedef(t, tr, "expand_s64_t")
	assert.Equal(t, "int64", tr.TranslateSpec(&s64.Type).String())
	s64ByName := make(map[string]*CDecl)
	for _, m := range s64.Members {
		s64ByName[m.Name] = m
	}
	assert.Equal(t, "1 << 32", s64ByName["EXP_SHIFT_ULL"].Expression)
	assert.Equal(t, "0x100000000", s64ByName["EXP_HEX_LL"].Expression)

	u64 := findEnumTypedef(t, tr, "expand_u64_t")
	assert.Equal(t, "uint64", tr.TranslateSpec(&u64.Type).String())
	u64ByName := make(map[string]*CDecl)
	for _, m := range u64.Members {
		u64ByName[m.Name] = m
	}
	assert.Empty(t, u64ByName["EXP_BITNOT_ULL"].Expression)
	assert.Equal(t, cc.UInt64Value(math.MaxUint64), u64ByName["EXP_BITNOT_ULL"].Value)
	assert.Equal(t, "1 << 63", u64ByName["EXP_SHIFT_63"].Expression)
}

func TestEnumCGOAliasLargeUint64Fallback(t *testing.T) {
	code := `
typedef enum {
	U64_ZERO = 0,
	U64_BIT63 = 1ULL << 63,
	U64_MAX = 0xFFFFFFFFFFFFFFFFULL,
} u64_cgo_t;
`
	tr := newEnumTestTranslator(t, code, ConstCGOAlias, true)
	spec := findEnumTypedef(t, tr, "u64_cgo_t")
	assert.Equal(t, "uint64", tr.TranslateSpec(&spec.Type).String())

	byName := make(map[string]*CDecl)
	for _, m := range spec.Members {
		byName[m.Name] = m
	}
	assert.Equal(t, "C.U64_ZERO", byName["U64_ZERO"].Expression)
	assert.Empty(t, byName["U64_BIT63"].Expression)
	assert.Equal(t, cc.UInt64Value(1<<63), byName["U64_BIT63"].Value)
	assert.Empty(t, byName["U64_MAX"].Expression)
	assert.Equal(t, cc.UInt64Value(math.MaxUint64), byName["U64_MAX"].Value)
}
