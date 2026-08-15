package main

import (
	"encoding/json"
	"testing"
)

const sample = `{
  "user": {"name": "张三", "age": 30, "tags": ["a", "b", "c"], "vip": true},
  "items": [
    {"id": 1, "price": 9.9, "name": "笔"},
    {"id": 2, "price": 19.9, "name": "本子"},
    {"id": 3, "name": "橡皮"}
  ],
  "empty": {},
  "emptyArr": [],
  "nothing": null,
  "user.name": "带点的键",
  "0": "数字键"
}`

func load(t *testing.T) any {
	t.Helper()
	var data any
	if err := json.Unmarshal([]byte(sample), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGet(t *testing.T) {
	data := load(t)
	cases := map[string]any{
		"user.name":      "张三",
		"user.age":       float64(30),
		"user.vip":       true,
		"user.tags.0":    "a", // 点分写法落到数组上要当下标
		"user.tags.-1":   "c", // 点分也认负下标
		"user.tags[0]":   "a",
		"user.tags[2]":   "c",
		"user.tags[-1]":  "c", // 负下标从末尾数
		"user.tags[-3]":  "a",
		"items[0].price": 9.9,
		"items[1].name":  "本子",
		"items[-1].name": "橡皮",
		"nothing":        nil,
		`$.user.name`:    "张三", // jq 风格的 $ 开头
		`.user.name`:     "张三",
		`user\.name`:     "带点的键", // 键名里的点要转义
		`["user.name"]`:  "带点的键", // 也可以用带引号的方括号
		`['user.name']`:  "带点的键",
	}
	for path, want := range cases {
		got, err := Get(data, path)
		if err != nil {
			t.Errorf("Get(%q): %v", path, err)
			continue
		}
		if got != want {
			t.Errorf("Get(%q) = %v(%T)，想要 %v(%T)", path, got, got, want, want)
		}
	}
}

// 空路径取根，不该是错误
func TestGetRoot(t *testing.T) {
	data := load(t)
	for _, p := range []string{"", "$", "."} {
		got, err := Get(data, p)
		if err != nil {
			t.Errorf("Get(%q): %v", p, err)
			continue
		}
		if _, ok := got.(map[string]any); !ok {
			t.Errorf("Get(%q) 应该返回根对象，得到 %T", p, got)
		}
	}
}

func TestGetErrors(t *testing.T) {
	data := load(t)
	cases := []string{
		"user.nope",      // 键不存在
		"user.tags[9]",   // 下标越界
		"user.tags[-9]",  // 负下标越界
		"user.name.deep", // 字符串没法再往下取
		"nothing.deep",   // null 没法往下取
		"user[0]",        // 对象上用不存在的数字键
		"items.name",     // 数组上用键名
		"user.tags[abc]", // 方括号里不是数字
		"user.tags[0",    // 方括号没闭合
		`user\`,          // 孤立反斜杠
	}
	for _, p := range cases {
		if _, err := Get(data, p); err == nil {
			t.Errorf("Get(%q) 应该报错", p)
		}
	}
}

// JSON 里数字键是合法的，对象上用数字下标要能命中
func TestGetNumericKeyOnObject(t *testing.T) {
	data := load(t)
	got, err := Get(data, "[0]")
	if err != nil {
		t.Fatal(err)
	}
	if got != "数字键" {
		t.Errorf("得到 %v", got)
	}
}

func TestParsePath(t *testing.T) {
	segs, err := ParsePath("a.b[0].c[-1]")
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 5 {
		t.Fatalf("想要 5 段，得到 %d: %+v", len(segs), segs)
	}
	if segs[0].Key != "a" || segs[1].Key != "b" {
		t.Errorf("前两段不对: %+v", segs[:2])
	}
	if !segs[2].IsIndex || segs[2].Index != 0 {
		t.Errorf("第三段该是下标 0: %+v", segs[2])
	}
	if !segs[4].IsIndex || segs[4].Index != -1 {
		t.Errorf("第五段该是下标 -1: %+v", segs[4])
	}
	// 空路径返回空段，不报错
	segs, err = ParsePath("")
	if err != nil || len(segs) != 0 {
		t.Errorf("空路径: %+v %v", segs, err)
	}
}

func TestEach(t *testing.T) {
	data := load(t)
	items, err := Get(data, "items")
	if err != nil {
		t.Fatal(err)
	}
	names, err := Each(items, "name")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 3 {
		t.Fatalf("想要 3 个名字，得到 %v", names)
	}
	if names[0] != "笔" || names[2] != "橡皮" {
		t.Errorf("名字不对: %v", names)
	}
	// 第三个元素没有 price，跳过而不是整体失败
	prices, err := Each(items, "price")
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) != 2 {
		t.Errorf("想要 2 个价格（跳过缺失的），得到 %v", prices)
	}
	// 顶层不是数组要报错
	if _, err := Each(data, "name"); err == nil {
		t.Error("对象上用 Each 应该报错")
	}
}

func TestGetMulti(t *testing.T) {
	data := load(t)
	names, err := GetMulti(data, "items[].name")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 3 || names[0] != "笔" || names[2] != "橡皮" {
		t.Errorf("items[].name = %v", names)
	}
	// 缺字段的元素跳过
	prices, err := GetMulti(data, "items[].price")
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) != 2 {
		t.Errorf("items[].price = %v，想要 2 个", prices)
	}
	// 不带 [] 时退化成 Get，也返回单元素列表
	one, err := GetMulti(data, "user.name")
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || one[0] != "张三" {
		t.Errorf("不带 [] 的结果 = %v", one)
	}
	// [] 用在非数组上要报错
	if _, err := GetMulti(data, "user[].name"); err == nil {
		t.Error("对象上用 [] 应该报错")
	}
	// 展开后直接取值，不再往下走
	all, err := GetMulti(data, "user.tags[]")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0] != "a" {
		t.Errorf("user.tags[] = %v", all)
	}
}

func TestKeys(t *testing.T) {
	data := load(t)
	user, _ := Get(data, "user")
	ks, err := Keys(user)
	if err != nil {
		t.Fatal(err)
	}
	// 必须排过序，否则 map 遍历随机，每次输出不一样
	want := []string{"age", "name", "tags", "vip"}
	if len(ks) != len(want) {
		t.Fatalf("得到 %v", ks)
	}
	for i := range want {
		if ks[i] != want[i] {
			t.Errorf("第 %d 个键 = %s，想要 %s（顺序必须稳定）", i, ks[i], want[i])
		}
	}
	// 数组返回下标
	tags, _ := Get(data, "user.tags")
	ks, _ = Keys(tags)
	if len(ks) != 3 || ks[0] != "0" {
		t.Errorf("数组的键 = %v", ks)
	}
	// 标量没有键
	if _, err := Keys("hello"); err == nil {
		t.Error("字符串应该没有键")
	}
}

func TestFlatten(t *testing.T) {
	var data any
	if err := json.Unmarshal([]byte(`{"a":{"b":[1,2]},"c":"x"}`), &data); err != nil {
		t.Fatal(err)
	}
	kvs := Flatten(data)
	got := map[string]any{}
	for _, kv := range kvs {
		got[kv.Path] = kv.Value
	}
	if got["a.b[0]"] != float64(1) {
		t.Errorf("a.b[0] = %v", got["a.b[0]"])
	}
	if got["a.b[1]"] != float64(2) {
		t.Errorf("a.b[1] = %v", got["a.b[1]"])
	}
	if got["c"] != "x" {
		t.Errorf("c = %v", got["c"])
	}
	// 排过序，输出可比对
	for i := 1; i < len(kvs); i++ {
		if kvs[i-1].Path > kvs[i].Path {
			t.Errorf("平铺结果没排序: %v", kvs)
			break
		}
	}
}

// 平铺出来的路径必须能拿回去查，键名带点的要转义
func TestFlattenPathsAreQueryable(t *testing.T) {
	data := load(t)
	for _, kv := range Flatten(data) {
		if kv.Path == "" {
			continue
		}
		if _, err := Get(data, kv.Path); err != nil {
			t.Errorf("平铺出的路径 %q 查不回去: %v", kv.Path, err)
		}
	}
}

// 空对象和空数组也要出现在平铺结果里，不然会以为这个键不存在
func TestFlattenEmptyContainers(t *testing.T) {
	data := load(t)
	paths := map[string]bool{}
	for _, kv := range Flatten(data) {
		paths[kv.Path] = true
	}
	if !paths["empty"] {
		t.Error("空对象没出现在平铺结果里")
	}
	if !paths["emptyArr"] {
		t.Error("空数组没出现在平铺结果里")
	}
}

func TestRender(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{"hello", "hello"}, // 字符串给裸的，方便塞进 shell 变量
		{"带引号\"的", `带引号"的`},
		{float64(30), "30"},
		{9.9, "9.9"},
		{true, "true"},
		{nil, "null"},
		{[]any{float64(1), float64(2)}, "[1,2]"},
		{map[string]any{"a": float64(1)}, `{"a":1}`},
	}
	for _, c := range cases {
		got, err := Render(c.in, false)
		if err != nil {
			t.Errorf("Render(%v): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Render(%v) = %q，想要 %q", c.in, got, c.want)
		}
	}
	// pretty 模式要带缩进
	got, _ := Render(map[string]any{"a": float64(1)}, true)
	if got == `{"a":1}` {
		t.Error("pretty 模式应该有缩进")
	}
}

// 中文不该被转成 \uXXXX
func TestRenderNoUnicodeEscape(t *testing.T) {
	got, err := Render(map[string]any{"name": "张三"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"name":"张三"}` {
		t.Errorf("中文被转义了: %s", got)
	}
}

func TestTypeName(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, "null"},
		{true, "bool"},
		{float64(30), "number(整数)"},
		{9.9, "number"},
		{"x", "string"},
		{[]any{1, 2}, "array(2 个)"},
		{map[string]any{"a": 1}, "object(1 个键)"},
	}
	for _, c := range cases {
		if got := TypeName(c.in); got != c.want {
			t.Errorf("TypeName(%v) = %q，想要 %q", c.in, got, c.want)
		}
	}
}
