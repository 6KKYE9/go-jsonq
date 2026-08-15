package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Get 按路径取值。路径写法：a.b.c、a.0.b、a[0].b 都行。
// 数组下标支持负数，-1 是最后一个，跟切片习惯一致。
func Get(data any, path string) (any, error) {
	segs, err := ParsePath(path)
	if err != nil {
		return nil, err
	}
	cur := data
	for i, seg := range segs {
		next, err := step(cur, seg)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", strings.Join(segsToStr(segs[:i+1]), "."), err)
		}
		cur = next
	}
	return cur, nil
}

// Seg 是路径的一段，要么是对象的键，要么是数组下标
type Seg struct {
	Key     string
	Index   int
	IsIndex bool
}

func segsToStr(segs []Seg) []string {
	out := make([]string, len(segs))
	for i, s := range segs {
		if s.IsIndex {
			out[i] = strconv.Itoa(s.Index)
		} else {
			out[i] = s.Key
		}
	}
	return out
}

// ParsePath 把 "a.b[0].c" 切成段。
// 键名里可能有点（比如 "user.name" 当一个键），这种要用 \. 转义。
func ParsePath(path string) ([]Seg, error) {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "$") // 兼容 jq 风格的 $ 开头
	path = strings.TrimPrefix(path, ".")
	if path == "" {
		return nil, nil // 空路径就是取根，不是错误
	}

	var segs []Seg
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			segs = append(segs, Seg{Key: cur.String()})
			cur.Reset()
		}
	}
	rs := []rune(path)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\\':
			// 转义下一个字符，让键名里能带点和方括号
			if i+1 < len(rs) {
				cur.WriteRune(rs[i+1])
				i++
				continue
			}
			return nil, fmt.Errorf("路径末尾有个孤立的反斜杠")
		case '.':
			flush()
		case '[':
			flush()
			end := -1
			for j := i + 1; j < len(rs); j++ {
				if rs[j] == ']' {
					end = j
					break
				}
			}
			if end < 0 {
				return nil, fmt.Errorf("方括号没闭合")
			}
			inner := strings.TrimSpace(string(rs[i+1 : end]))
			// 引号包起来的当键名，不然当下标
			if len(inner) >= 2 && (inner[0] == '"' || inner[0] == '\'') &&
				inner[len(inner)-1] == inner[0] {
				segs = append(segs, Seg{Key: inner[1 : len(inner)-1]})
			} else {
				n, err := strconv.Atoi(inner)
				if err != nil {
					return nil, fmt.Errorf("方括号里得是数字或带引号的键名，看到 %q", inner)
				}
				segs = append(segs, Seg{Index: n, IsIndex: true})
			}
			i = end
		default:
			cur.WriteRune(rs[i])
		}
	}
	flush()
	return segs, nil
}

func step(cur any, seg Seg) (any, error) {
	switch v := cur.(type) {
	case map[string]any:
		if seg.IsIndex {
			// 下标用在对象上，试试当字符串键，JSON 里数字键是合法的
			k := strconv.Itoa(seg.Index)
			if val, ok := v[k]; ok {
				return val, nil
			}
			return nil, fmt.Errorf("这是个对象，没有下标 %d", seg.Index)
		}
		val, ok := v[seg.Key]
		if !ok {
			return nil, fmt.Errorf("没有这个键")
		}
		return val, nil
	case []any:
		idx := seg.Index
		if !seg.IsIndex {
			// a.0 这种点分写法解析时看不出是下标还是键名，
			// 落到数组上了就按下标解释；真不是数字才报错
			n, err := strconv.Atoi(seg.Key)
			if err != nil {
				return nil, fmt.Errorf("这是个数组，要取下标；想取每个元素的 %q 用 -each", seg.Key)
			}
			idx = n
		}
		orig := idx // 报错时要说用户写的那个下标，不是折算后的
		if idx < 0 {
			idx += len(v) // -1 是最后一个
		}
		if idx < 0 || idx >= len(v) {
			return nil, fmt.Errorf("下标 %d 越界，数组只有 %d 个元素", orig, len(v))
		}
		return v[idx], nil
	case nil:
		return nil, fmt.Errorf("值是 null，没法往下取")
	default:
		return nil, fmt.Errorf("%T 没法再往下取了", cur)
	}
}

// Each 对数组的每个元素取同一个路径，返回结果列表。
// 取不到的元素跳过而不是整个失败，因为数组里字段缺失很常见。
func Each(data any, path string) ([]any, error) {
	arr, ok := data.([]any)
	if !ok {
		return nil, fmt.Errorf("-each 要求这里是数组，实际是 %s", TypeName(data))
	}
	var out []any
	for _, item := range arr {
		v, err := Get(item, path)
		if err != nil {
			continue
		}
		out = append(out, v)
	}
	return out, nil
}

// GetMulti 支持 items[].name 这种写法：[] 表示「展开这个数组，
// 对每个元素继续往下取」。返回值总是列表，哪怕只有一个结果。
func GetMulti(data any, path string) ([]any, error) {
	i := strings.Index(path, "[]")
	if i < 0 {
		v, err := Get(data, path)
		if err != nil {
			return nil, err
		}
		return []any{v}, nil
	}
	before := strings.TrimSuffix(path[:i], ".")
	after := strings.TrimPrefix(path[i+2:], ".")

	arr, err := Get(data, before)
	if err != nil {
		return nil, err
	}
	items, ok := arr.([]any)
	if !ok {
		return nil, fmt.Errorf("%s 不是数组，是 %s", before, TypeName(arr))
	}
	var out []any
	for _, item := range items {
		// 后面还有 []，递归展开；缺字段的元素跳过
		vals, err := GetMulti(item, after)
		if err != nil {
			continue
		}
		out = append(out, vals...)
	}
	return out, nil
}

// Keys 列出对象的所有键，排好序。数组则返回下标。
func Keys(data any) ([]string, error) {
	switch v := data.(type) {
	case map[string]any:
		out := make([]string, 0, len(v))
		for k := range v {
			out = append(out, k)
		}
		sort.Strings(out) // Go 的 map 遍历顺序是随机的，不排序每次输出都不一样
		return out, nil
	case []any:
		out := make([]string, len(v))
		for i := range v {
			out[i] = strconv.Itoa(i)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%T 没有键", data)
	}
}

// Flatten 把嵌套结构压成「路径 = 值」的平铺列表，用来找某个值藏在哪
func Flatten(data any) []KV {
	var out []KV
	walk("", data, &out)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// KV 是一条平铺后的路径和它的值
type KV struct {
	Path  string
	Value any
}

func walk(prefix string, v any, out *[]KV) {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			*out = append(*out, KV{prefix, map[string]any{}})
			return
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			walk(join(prefix, escapeKey(k)), x[k], out)
		}
	case []any:
		if len(x) == 0 {
			*out = append(*out, KV{prefix, []any{}})
			return
		}
		for i, item := range x {
			walk(fmt.Sprintf("%s[%d]", prefix, i), item, out)
		}
	default:
		*out = append(*out, KV{prefix, v})
	}
}

// escapeKey 键名里有点或方括号时转义掉，不然平铺出来的路径没法再拿去查
func escapeKey(k string) string {
	k = strings.ReplaceAll(k, `\`, `\\`)
	k = strings.ReplaceAll(k, ".", `\.`)
	k = strings.ReplaceAll(k, "[", `\[`)
	return k
}

func join(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// Render 把取到的值输出成文本。字符串直接给裸的，
// 不带引号，这样能直接塞进 shell 变量里用。
func Render(v any, pretty bool) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	if v == nil {
		return "null", nil
	}
	switch v.(type) {
	case bool, float64:
		return fmt.Sprint(v), nil
	}
	var b []byte
	var err error
	if pretty {
		b, err = json.MarshalIndent(v, "", "  ")
	} else {
		b, err = json.Marshal(v)
	}
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// TypeName 说人话的类型名，JSON 里没有 int，数字全是 float64
func TypeName(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case float64:
		if x == float64(int64(x)) {
			return "number(整数)"
		}
		return "number"
	case string:
		return "string"
	case []any:
		return fmt.Sprintf("array(%d 个)", len(x))
	case map[string]any:
		return fmt.Sprintf("object(%d 个键)", len(x))
	default:
		return fmt.Sprintf("%T", v)
	}
}
