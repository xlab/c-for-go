package translator

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"modernc.org/cc/v4"
)

type CEnumSpec struct {
	Tag      string
	Typedef  string
	Members  []*CDecl
	Type     CTypeSpec
	Pointers uint8
	InnerArr ArraySpec
	OuterArr ArraySpec

	min int64
	max uint64
}

func (c *CEnumSpec) PromoteType(v Value) *CTypeSpec {
	var (
		int32Spec  = CTypeSpec{Base: "int"}
		uint32Spec = CTypeSpec{Base: "int", Unsigned: true}
		int64Spec  = CTypeSpec{Base: "long", Long: true}
		uint64Spec = CTypeSpec{Base: "long", Long: true, Unsigned: true}
	)

	var signed int64
	var unsigned uint64
	var isSigned bool

	switch val := v.(type) {
	case cc.Int64Value:
		signed, isSigned = int64(val), true
	case cc.UInt64Value:
		unsigned = uint64(val)
	case int:
		signed, isSigned = int64(val), true
	case int8:
		signed, isSigned = int64(val), true
	case int16:
		signed, isSigned = int64(val), true
	case int32:
		signed, isSigned = int64(val), true
	case int64:
		signed, isSigned = val, true
	case uint:
		unsigned = uint64(val)
	case uint8:
		unsigned = uint64(val)
	case uint16:
		unsigned = uint64(val)
	case uint32:
		unsigned = uint64(val)
	case uint64:
		unsigned = val
	}

	if isSigned {
		if signed < c.min {
			c.min = signed
		}
		if signed > 0 && uint64(signed) > c.max {
			c.max = uint64(signed)
		}
	} else if unsigned > c.max {
		c.max = unsigned
	}

	switch {
	case c.min >= math.MinInt32 && c.max <= math.MaxInt32:
		c.Type = int32Spec
	case c.min >= 0 && c.max <= math.MaxUint32:
		c.Type = uint32Spec
	case c.max <= math.MaxInt64:
		c.Type = int64Spec
	default:
		c.Type = uint64Spec
	}

	return &c.Type
}

func (spec CEnumSpec) String() string {
	buf := new(bytes.Buffer)
	writePrefix := func() {
		buf.WriteString("enum ")
	}

	switch {
	case len(spec.Typedef) > 0:
		buf.WriteString(spec.Typedef)
	case len(spec.Tag) > 0:
		writePrefix()
		buf.WriteString(spec.Tag)
	case len(spec.Members) > 0:
		var members []string
		for _, m := range spec.Members {
			members = append(members, m.String())
		}
		membersColumn := strings.Join(members, ",\n")
		writePrefix()
		fmt.Fprintf(buf, " {%s}", membersColumn)
	default:
		writePrefix()
	}

	buf.WriteString(arrs(spec.OuterArr))
	buf.WriteString(ptrs(spec.Pointers))
	buf.WriteString(arrs(spec.InnerArr))
	return buf.String()
}

func (c *CEnumSpec) SetPointers(n uint8) {
	c.Pointers = n
}

func (c *CEnumSpec) Kind() CTypeKind {
	return EnumKind
}

func (c *CEnumSpec) IsComplete() bool {
	return len(c.Members) > 0
}

func (c *CEnumSpec) IsOpaque() bool {
	return len(c.Members) == 0
}

func (c CEnumSpec) Copy() CType {
	return &c
}

func (c *CEnumSpec) GetBase() string {
	if len(c.Typedef) > 0 {
		return c.Typedef
	}
	return c.Tag
}

func (c *CEnumSpec) SetRaw(x string) {
	c.Typedef = x
}

func (c *CEnumSpec) GetTag() string {
	return c.Tag
}

func (c *CEnumSpec) CGoName() string {
	if len(c.Typedef) > 0 {
		return c.Typedef
	}
	return "enum_" + c.Tag
}

func (c *CEnumSpec) AddOuterArr(size uint64) {
	c.OuterArr.AddSized(size)
}

func (c *CEnumSpec) AddInnerArr(size uint64) {
	c.InnerArr.AddSized(size)
}

func (c *CEnumSpec) OuterArraySizes() []ArraySizeSpec {
	return c.OuterArr.Sizes()
}

func (c *CEnumSpec) InnerArraySizes() []ArraySizeSpec {
	return c.InnerArr.Sizes()
}

func (c *CEnumSpec) OuterArrays() ArraySpec {
	return c.OuterArr
}

func (c *CEnumSpec) InnerArrays() ArraySpec {
	return c.InnerArr
}

func (c *CEnumSpec) GetPointers() uint8 {
	return c.Pointers
}

func (c *CEnumSpec) IsConst() bool {
	// could be c.Const
	return false
}

func (c CEnumSpec) AtLevel(level int) CType {
	spec := c
	var outerArrSpec ArraySpec
	for i, size := range spec.OuterArr.Sizes() {
		if i < int(level) {
			continue
		} else if i == 0 {
			spec.Pointers = 1
			continue
		}
		outerArrSpec.AddSized(size.N)
	}
	if int(level) > len(spec.OuterArr) {
		if delta := int(spec.Pointers) + len(spec.OuterArr.Sizes()) - int(level); delta > 0 {
			spec.Pointers = uint8(delta)
		}
	}
	spec.OuterArr = outerArrSpec
	spec.InnerArr = ArraySpec("")
	return &spec
}
