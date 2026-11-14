package compiler

import (
	"fmt"
	"github.com/viant/endly/model/criteria/eval"
	"github.com/viant/toolbox"
	"github.com/viant/toolbox/data"
	"strconv"
	"strings"
)

type binary struct {
	x, y *operand
	trim bool
}

func NewBinary(op string, operands ...*Operand) New {
	switch op {
	case "!", "=", "==", ":/", ":!/", ":~/", ":", ":!", "<>", "!=", "<", ">", "<=", ">=", "contains", "contains!", "&&", "||":
	default:
		return func() (eval.Compute, error) {
			return nil, fmt.Errorf("unsupported operator: %v", op)
		}
	}

	return func() (eval.Compute, error) {
		expr := &binary{
			x:    operands[0].operand(),
			y:    operands[1].operand(),
			trim: strings.Contains(op, ":/"),
		}
		switch op {
		case ":", "=", "==":
			return expr.equal, nil
		case "!", "<>", ":!", "!=":
			return expr.notEqual, nil
		case "<":
			return expr.lessThan, nil
		case ">":
			return expr.greaterThan, nil
		case "<=":
			return expr.lessThanEqual, nil
		case ">=":
			return expr.greaterThanEqual, nil
		case "contains", ":/":
			return expr.contains, nil
		case "contains!", ":!/":
			return expr.notContains, nil
		case "&&":
			return expr.and, nil
		case "||":
			return expr.or, nil
		default:
			return nil, fmt.Errorf("unsupported operator: %v", op)
		}
	}
}
func (b *binary) xValue(state data.Map) (interface{}, bool, error) {
	return b.x.Value(state)
}

func (b *binary) yValue(state data.Map) (interface{}, bool, error) {
	return b.y.Value(state)
}

func (b *binary) equal(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return nil, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return nil, false, errY
	}
	switch x.(type) {
	case string:
		y = toolbox.AsString(y)
	case int:
		y = toolbox.AsInt(y)
	case int64:
		// Compare native JSON integers without a float64 round trip.
		if integer, ok := y.(int); ok {
			y = int64(integer)
		} else if b.y.literal != nil && b.y.literal.Type == "numeric" {
			if integer, err := strconv.ParseInt(b.y.literal.Value, 10, 64); err == nil {
				y = integer
			}
		}
	case float64:
		y = toolbox.AsFloat(y)
	case bool:
		y = toolbox.AsBoolean(y)

	}

	if !hasX && !hasY {
		return false, false, nil
	}
	if hasX != hasY {
		return false, true, nil
	}
	return x == y, true, nil
}

func (b *binary) notEqual(state data.Map) (interface{}, bool, error) {
	ret, has, err := b.equal(state)
	if err != nil {
		return false, false, err
	}
	eval := false
	ok := false
	if has {
		eval, ok = ret.(bool)
		if !ok {
			return nil, false, fmt.Errorf("expected boolean but had: %T", ret)
		}
		return !eval, has, nil
	}
	return eval, has, nil
}

func (b *binary) lessThan(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return false, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return false, false, errY
	}

	if !hasX && !hasY {
		return false, false, nil
	}
	xNum, err := numericOperand(x)
	if err != nil {
		return false, true, err
	}
	yNum, err := numericOperand(y)
	if err != nil {
		return false, true, err
	}
	return xNum < yNum, true, nil
}

func (b *binary) lessThanEqual(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return false, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return false, false, errY
	}

	if !hasX && !hasY {
		return false, false, nil
	}
	xNum, err := numericOperand(x)
	if err != nil {
		return false, true, err
	}
	yNum, err := numericOperand(y)
	if err != nil {
		return false, true, err
	}
	return xNum <= yNum, true, nil

}

func (b *binary) greaterThanEqual(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return false, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return false, false, errY
	}

	if !hasX && !hasY {
		return false, false, nil
	}
	xNum, err := numericOperand(x)
	if err != nil {
		return false, true, err
	}
	yNum, err := numericOperand(y)
	if err != nil {
		return false, true, err
	}
	return xNum >= yNum, true, nil
}

func (b *binary) greaterThan(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return nil, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return nil, false, errY
	}

	if !hasX && !hasY {
		return nil, false, nil
	}
	xNum, err := numericOperand(x)
	if err != nil {
		return false, true, err
	}
	yNum, err := numericOperand(y)
	if err != nil {
		return false, true, err
	}
	return xNum > yNum, true, nil
}

func (b *binary) contains(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return false, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return false, false, errY
	}

	if !hasX && !hasY {
		return true, false, nil
	}
	if y == "$" && !hasX { //is variable unexpanded - backward compatiblity
		return true, true, nil
	}
	xText := toolbox.AsString(x)
	yText := toolbox.AsString(y)
	if b.trim {
		yText = strings.TrimRight(yText, "/")
	}
	return strings.Contains(xText, yText), true, nil
}

func (b *binary) notContains(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return false, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return false, false, errY
	}

	if !hasX && !hasY {
		return false, false, nil
	}
	xText := toolbox.AsString(x)
	yText := toolbox.AsString(y)
	return !strings.Contains(xText, yText), true, nil
}

func (b *binary) and(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return false, false, errX

	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return false, false, errY
	}

	if !hasX && !hasY {
		return false, false, nil
	}
	xBool := toolbox.AsBoolean(x)
	if !xBool {
		return false, true, nil
	}
	yBool := toolbox.AsBoolean(y)
	return xBool && yBool, true, nil
}

func (b *binary) or(state data.Map) (interface{}, bool, error) {
	x, hasX, errX := b.xValue(state)
	if errX != nil {
		return false, false, errX
	}

	xBool := toolbox.AsBoolean(x)
	if xBool {
		return true, true, nil
	}
	y, hasY, errY := b.yValue(state)
	if errY != nil {
		return false, false, errY
	}
	if !hasX && !hasY {
		return false, false, nil
	}

	yBool := toolbox.AsBoolean(y)
	return xBool || yBool, true, nil
}

// Numeric comparisons retain legacy nil/boolean numeric semantics, but an
// unresolved UDF or other nonnumeric string is never silently converted to zero.
func numericOperand(value interface{}) (float64, error) {
	if value == nil {
		return 0, nil
	}
	number, err := toolbox.ToFloat(value)
	if err != nil {
		return 0, fmt.Errorf("numeric comparison operand is not numeric (%T)", value)
	}
	return number, nil
}
