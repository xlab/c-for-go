package generator

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tl "github.com/xlab/c-for-go/translator"
	"modernc.org/cc/v4"
)

func generateEnumConstCode(t *testing.T, header string, enumRule tl.ConstRule, typeTips tl.TypeTips) string {
	t.Helper()
	config, err := cc.NewConfig(runtime.GOOS, runtime.GOARCH)
	require.NoError(t, err)
	sources := []cc.Source{
		{Name: "<builtin>", Value: "typedef unsigned size_t; int __predefined_declarator;"},
		{Name: "large_enum.h", Value: header},
	}
	ast, err := cc.Translate(config, sources)
	require.NoError(t, err)

	tr, err := tl.New(&tl.Config{
		ConstRules: tl.ConstRules{
			tl.ConstEnum: enumRule,
		},
		TypeTips: typeTips,
		Rules: tl.Rules{
			tl.TargetGlobal: {
				{Action: tl.ActionAccept, From: ".*"},
			},
			tl.TargetType: {
				{Action: tl.ActionReplace, From: "^example_", To: ""},
				{Transform: tl.TransformExport},
			},
		},
		LongIs64Bit: ast.ABI.Types[cc.Long].Size == 8,
	})
	require.NoError(t, err)
	tr.Learn(ast)

	gen, err := New("enumtest", &Config{
		PackageName: "enumtest",
		Includes:    []string{"large_enum.h"},
	}, tr)
	require.NoError(t, err)
	gen.DisableTimestamps()

	goHelpers := new(bytes.Buffer)
	chHelpers := new(bytes.Buffer)
	ccHelpers := new(bytes.Buffer)
	done := make(chan struct{})
	go func() {
		gen.MonitorAndWriteHelpers(goHelpers, chHelpers, ccHelpers)
		close(done)
	}()

	out := new(bytes.Buffer)
	gen.WritePackageHeader(out)
	if enumRule == tl.ConstCGOAlias {
		gen.WriteIncludes(out)
	}
	n := gen.WriteConst(out)
	require.Greater(t, n, 0)
	gen.Close()
	<-done

	return out.String()
}

func TestLargeEnumConstGenerationAndCGoBuild(t *testing.T) {
	header := `
typedef enum {
	STATUS_INIT = 0,
	STATUS_STARTED = 1,
	STATUS_RUNNING = 2,
	STATUS_FAILED = 0xFFFFFFFF,
} example_status_t;

typedef enum {
	SMALL_A = 0,
	SMALL_B = 1,
} example_small_t;

typedef enum {
	MIXED_NEG = -1,
	MIXED_MAX = 0xFFFFFFFF,
} example_mixed_t;

typedef enum {
	BIG64_INIT = 0,
	BIG64_FLAG = 1ULL << 32,
} example_big64_t;

typedef enum {
	U64_INIT = 0,
	U64_HIGH = 1ULL << 63,
	U64_MAX = 0xFFFFFFFFFFFFFFFFULL,
} example_u64_t;

typedef enum {
	EXPR_U32 = 0xFFFFFFFFU,
	EXPR_NOT_U = ~0U,
	EXPR_SHIFT = 1U << 31,
} example_expr_t;
`
	for _, rule := range []tl.ConstRule{tl.ConstEval, tl.ConstExpand, tl.ConstCGOAlias} {
		t.Run("rule_"+string(rule), func(t *testing.T) {
			code := generateEnumConstCode(t, header, rule, nil)

			assert.Contains(t, code, "type Status_t uint32")
			assert.Contains(t, code, "type Small_t int32")
			assert.Contains(t, code, "type Mixed_t int64")
			assert.Contains(t, code, "type Big64_t int64")
			assert.Contains(t, code, "type U64_t uint64")
			assert.Contains(t, code, "type Expr_t uint32")

			// Verify the generated Go package actually compiles (including cgo for ConstCGOAlias).
			tmpDir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module enumtest\n\ngo 1.17\n"), 0644))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "large_enum.h"), []byte(header), 0644))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "cgo_helpers.h"), []byte("#pragma once\n"), 0644))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "const.go"), []byte(code), 0644))

			cmd := exec.Command("go", "build", "./...")
			cmd.Dir = tmpDir
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, "generated code failed to compile for rule %s:\n%s\n\ncode:\n%s", rule, string(output), code)
		})
	}
}

func TestEnumUnsignedTipStillApplies(t *testing.T) {
	header := `
typedef enum {
	SMALL_A = 0,
	SMALL_B = 1,
} example_small_t;

typedef enum {
	BIG64_A = 0,
	BIG64_B = 0x100000000ULL,
} example_big64_t;
`
	tips := tl.TypeTips{
		tl.TipScopeEnum: {
			{Target: "^Small_t$", Tips: tl.Tips{tl.TipTypeUnsigned}},
			{Target: "^Big64_t$", Tips: tl.Tips{tl.TipTypeUnsigned}},
		},
	}
	code := generateEnumConstCode(t, header, tl.ConstEval, tips)
	assert.Contains(t, code, "type Small_t uint32")
	assert.Contains(t, code, "type Big64_t uint64")
}
