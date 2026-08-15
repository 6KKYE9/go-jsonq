package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	file := flag.String("f", "", "从文件读，默认读标准输入")
	pretty := flag.Bool("p", false, "输出格式化的 JSON")
	each := flag.Bool("each", false, "顶层是数组时，对每个元素取同一路径")
	keys := flag.Bool("keys", false, "列出该路径下的所有键")
	typ := flag.Bool("type", false, "只说这个值是什么类型")
	flat := flag.Bool("flat", false, "把整个结构平铺成「路径 = 值」")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "用法: jsonq [选项] [路径]")
		fmt.Fprintln(os.Stderr, `  cat a.json | jsonq user.name`)
		fmt.Fprintln(os.Stderr, `  jsonq -f a.json 'items[0].price'`)
		fmt.Fprintln(os.Stderr, `  jsonq -f a.json -each 'name'`)
		fmt.Fprintln(os.Stderr, `  jsonq -f a.json -flat`)
		flag.PrintDefaults()
	}
	flag.Parse()

	raw, err := readInput(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		fmt.Fprintf(os.Stderr, "JSON 解析失败: %v\n", err)
		os.Exit(1)
	}

	path := ""
	if flag.NArg() > 0 {
		path = flag.Arg(0)
	}

	if *flat {
		for _, kv := range Flatten(data) {
			s, err := Render(kv.Value, false)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			p := kv.Path
			if p == "" {
				p = "."
			}
			fmt.Printf("%s = %s\n", p, s)
		}
		return
	}

	// 路径里写了 [] 就是要展开数组，等于自动开了 -each
	if *each || strings.Contains(path, "[]") {
		var vals []any
		var err error
		if strings.Contains(path, "[]") {
			vals, err = GetMulti(data, path)
		} else {
			vals, err = Each(data, path)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, v := range vals {
			s, err := Render(v, *pretty)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(s)
		}
		return
	}

	v, err := Get(data, path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if *typ {
		fmt.Println(TypeName(v))
		return
	}
	if *keys {
		ks, err := Keys(v)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, k := range ks {
			fmt.Println(k)
		}
		return
	}

	s, err := Render(v, *pretty)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(s)
}

func readInput(file string) ([]byte, error) {
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("读 %s 失败: %w", file, err)
		}
		return b, nil
	}
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		return nil, fmt.Errorf("读标准输入失败: %w", err)
	}
	if len(b) == 0 {
		return nil, fmt.Errorf("没有输入，用 -f 指定文件或从管道喂进来")
	}
	return b, nil
}
