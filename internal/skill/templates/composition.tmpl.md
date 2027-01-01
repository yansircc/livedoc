# Composition

Guidance, not a gate. The user's brief, length, and format win over anything here.

## Conclusion, evidence, uncertainty

**Conclusion.** One or two sentences a reader could repeat after closing the page. Include scope: for whom, over what period, under which assumption.

| Weak | Stronger |
|---|---|
| 本周进展顺利 | 灰度可以按期扩到 50%，前提是周三前修复重复扣款 |
| 方案 B 更好 | 日订单低于 5 万时选 B；超过后两者成本接近，需要重新评估 |

**Evidence.** Give the reader enough to check the claim: source, date, sample or measurement method. Mark the kind of support when it is not obvious:

- measured — 实测，附环境与样本量
- reported — 来自他人或官方文档，附出处与日期
- inferred — 推断，说明依据

**Uncertainty.** State what is missing and what it would change. 「样本只有 3 天，未覆盖月末高峰；若高峰延迟超过 800 ms，结论改为暂缓」 helps the reader. 「数据仅供参考」 does not. Keep it beside the claim it limits.

Numbers need a unit, a period, and a comparison base. If data is synthetic or illustrative, say so at the top of the report and wherever a figure could be quoted alone.

## Common reports

These are starting points; drop any part the reader does not need.

**Status report** — reader: decides whether to intervene.
1. Overall state and the decision or help needed
2. Progress against the plan, with the measure used
3. Risks: impact, owner, next date
4. What happens next

**Comparison** — reader: picks an option.
1. Recommendation and the conditions under which it flips
2. Criteria and why they matter here, before the scores
3. Side-by-side facts in one `table`, each with its basis
4. What was not tested

**Tutorial** — reader: completes a task.
1. End result, prerequisites, time if it was actually measured
2. Steps in order; each has an action, the command, and how to tell it worked
3. Failures people really hit, and how to undo

## Choosing a surface

Write the content first, then look at its shape.

| Content | Surface |
|---|---|
| Argument, explanation | `paragraph` |
| The one thing not to miss | `callout` — more than two or three per report and none stands out |
| Same attributes across several items | `table` |
| A few figures read at a glance | `stat` in `columns` |
| Order in time | `timeline` |
| Relationships or flow that prose cannot carry | `diagram` |
| Terms the reader must look up | `definition` |
| Detail only some readers need | `details`; never hide the conclusion or a key limitation there |
| Alternative versions of one thing (OS, role) | `tabs`; not for content readers must compare |
| A what-if the reader will really try | `cells` + `input` |

There is no target number of surfaces. Converting good prose into cards makes it harder to read.
