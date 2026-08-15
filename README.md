# go-jsonq

接口返回一坨 JSON，我只想知道 `data.list[0].orderId` 是多少。装 jq 要下载，在线格式化工具不敢粘生产数据，最后靠 `Ctrl+F` 在浏览器里瞪着看。

```bash
curl -s api/orders | jsonq 'data.list[0].orderId'
```

一个单文件二进制，扔到服务器上就能用。

## 用法

```bash
jsonq -f a.json user.name           # 取值
jsonq -f a.json 'items[0].price'    # 数组下标
jsonq -f a.json 'items[-1].name'    # 负下标，-1 是最后一个
jsonq -f a.json 'items[].name'      # [] 展开数组，取每个元素的字段
jsonq -f a.json -each 'name'        # 顶层就是数组时用这个
jsonq -f a.json -keys user          # 这个对象有哪些键
jsonq -f a.json -type user.age      # 这是什么类型
jsonq -f a.json -flat               # 整个结构平铺成「路径 = 值」
jsonq -f a.json -p items            # 格式化输出
cat a.json | jsonq user.name        # 管道也行
```

路径写法随你喜欢，这些都等价：

```
user.tags[0]
user.tags.0
$.user.tags[0]
.user.tags[0]
```

## 几个用起来舒服的决定

**字符串输出不带引号。** `jsonq user.name` 给你 `张三` 而不是 `"张三"`，能直接塞进 shell 变量。要带引号的 JSON 就套一层数组或用 `-p`。

**`-flat` 出来的路径能直接拿回去查。** 键名里有点的（比如 `{"user.name": "x"}`）会自动转义成 `user\.name`，复制粘贴就能用。这条有测试守着——平铺出的每个路径都会再查一遍确认。

**展开数组允许字段缺失。** `items[].price` 遇到没有 `price` 的元素就跳过，不会整个查询失败。日志和接口数据里字段缺失太常见了。`[]` 可以套多层，`data[].list[].id` 也行。

**键的顺序是稳定的。** Go 的 map 遍历顺序随机，`-keys` 和 `-flat` 都排过序，同样的输入永远给同样的输出，能拿去 diff。

**报错说人话。** 告诉你在哪一段断的、那个值是什么类型、数组到底有几个元素，而不是干巴巴一句 `null`。

## 当库用

`Get(data, path)` 取单个值，`GetMulti(data, path)` 处理带 `[]` 的展开，`Each(data, path)` 对数组批量取，`Keys(v)` 列键，`Flatten(v)` 平铺，`Render(v, pretty)` 输出，`TypeName(v)` 报类型，`ParsePath(s)` 单独解析路径。

MIT License。
