package datastar

import (
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Literal renders a data value as a JavaScript literal that is safe inside an
// expression.
//
// Strings become quoted string literals; finite numbers, booleans, and nil
// map to their JavaScript forms; maps and slices are rendered recursively with
// sorted map keys. Values that have no JavaScript literal form panic. Never
// pass trusted JavaScript to Literal: expressions stay explicit in the helper
// that consumes them.
func Literal(value any) string {
	return literalValue(reflect.ValueOf(value))
}

func literalValue(value reflect.Value) string {
	if !value.IsValid() {
		return "null"
	}
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if value.IsNil() {
			return "null"
		}
		return literalValue(value.Elem())
	case reflect.String:
		return quoteJSString(value.String())
	case reflect.Bool:
		return strconv.FormatBool(value.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(value.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(value.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		number := value.Float()
		if math.IsNaN(number) || math.IsInf(number, 0) {
			panic("datastar: Literal cannot render a non-finite number")
		}
		bitSize := 64
		if value.Kind() == reflect.Float32 {
			bitSize = 32
		}
		return strconv.FormatFloat(number, 'g', -1, bitSize)
	case reflect.Map:
		return literalMap(value)
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice && value.IsNil() {
			return "null"
		}
		parts := make([]string, 0, value.Len())
		for i := 0; i < value.Len(); i++ {
			parts = append(parts, literalValue(value.Index(i)))
		}
		return "[" + strings.Join(parts, ",") + "]"
	default:
		panic("datastar: Literal cannot render " + value.Type().String())
	}
}

type literalPair struct {
	key   string
	value reflect.Value
}

func literalMap(value reflect.Value) string {
	if value.IsNil() {
		return "null"
	}
	if value.Type().Key().Kind() != reflect.String {
		panic("datastar: Literal object keys must be strings, not " + value.Type().Key().String())
	}
	pairs := make([]literalPair, 0, value.Len())
	iter := value.MapRange()
	for iter.Next() {
		pairs = append(pairs, literalPair{key: iter.Key().String(), value: iter.Value()})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].key < pairs[j].key })
	parts := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		parts = append(parts, quoteJSString(pair.key)+":"+literalValue(pair.value))
	}
	return "{" + strings.Join(parts, ",") + "}"
}
