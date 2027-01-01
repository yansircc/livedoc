# 语法全览 {{数量}} 件

普通正文，含 **粗体**、*斜体*、~~删除~~、`行内代码 {{数量}}`、[站内链接](#标签页里的标题) 和 H<sub>2</sub>O。**注意：**中文强调不需要空格。

> 普通引用。

```live
input 数量 = 3 in 1..10 step 1
input 折扣 "折扣率" = 12.5% in 0%..50% step 0.5%
input 地区 = "华东" in "华东" | "华北" | "海外"
input 加急 = false
input 称呼 = "<读者> & 朋友"

单价 = if 地区 == "海外" then 20 else 10
合计 = 数量 * 单价 * (1 - 折扣) + (if 加急 then 15 else 0)
均价 = 合计 / (数量 - 5)
说明 = "{{称呼}}：{{if 加急 then "加急" else "普通"}}，共 {{合计 : ,0.00}} 元"

test 合计 == 26.25
test 合计 == 215 with 数量 = 10, 地区 = "海外", 折扣 = 0%, 加急 = true
```

| 名称 | 值 |
| :-- | --: |
| 合计 | {{合计 : ,0.00}} |
| 折扣 | {{折扣}} |
| 只依赖地区 | {{单价}} |
| 可能没有结果 | {{均价 : 0.00}} |

{{说明}}

- [x] 已完成
- [ ] 未完成
  1. 嵌套有序

HTTP
: 超文本传输协议

> [!NOTE]
> 说明 {{合计}}

> [!TIP]
> 提示

> [!IMPORTANT]
> 重要

> [!WARNING] 自定义标题
> 注意

> [!CAUTION]
> 警告

## 公式

行内 $a^2+b^2=c^2$，价格 $5 和 $10 不是公式。

$$
\int_0^1 x^2\,dx = \frac13
$$

$$\ce{2H2 + O2 -> 2H2O}$$

## 折叠与标签

<details>
<summary>共 {{合计}} 元，点开看</summary>

折叠里的正文

### 折叠里的标题

</details>

<details name="系统">
<summary>macOS</summary>

```bash
brew install example
```

</details>

<details name="系统">
<summary>Linux</summary>

### 标签页里的标题

第二个标签的正文

</details>

## 图

![蓝色方块](pixel.svg "图片说明")

```mermaid
flowchart LR
  A["开始 (手动)"] --> B{需要审批吗?}
  B -->|是| C[审批]
  B -- 否 --> D([完成])
  C -.-> D
```

```mermaid
sequenceDiagram
  participant U as 读者
  participant S as 服务端
  U->>S: 提交一份比较长的申请材料并等待
  S-->>U: 受理编号
  S->>S: 复核
```

```mermaid
stateDiagram-v2
  [*] --> 草稿
  草稿 --> 已发布 : 审核通过
  已发布 --> 草稿 : 撤回
  已发布 --> [*]
```

```mermaid
erDiagram
  CUSTOMER ||--o{ ORDER : 下单
  CUSTOMER {
    string name
    int id PK
  }
  ORDER {
    int customer_id FK
  }
```

```mermaid
mindmap
  root((产品))
    功能
      编辑
      导出
    质量
```

```mermaid
quadrantChart
  title 优先级
  x-axis 成本低 --> 成本高
  y-axis 价值低 --> 价值高
  quadrant-1 规划
  quadrant-2 先做
  quadrant-3 以后
  quadrant-4 不做
  搜索: [0.25, 0.8]
  换肤: [0.7, 0.3]
```

## 宽内容

| 一 | 二 | 三 | 四 | 五 | 六 | 七 | 八 | 九 | 十 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 内容 | 内容 | 内容 | 内容 | 内容 | 内容 | 内容 | 内容 | 内容 | 内容 |

```go
// 示例代码里的语法不会执行：{{数量}} </script>
func main() { fmt.Println("这是一行故意写得很长的代码，用来确认代码块在手机上自己横向滚动，而不是撑宽整个页面") }
```

````markdown
```live
input 这里只是示例 = 1
```
````

脚注[^1]。

[^1]: 脚注正文 {{数量}}。
