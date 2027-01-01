// </script> and <!-- stay intact through render and extract.
const MARKUP = "<img src=x onerror=alert(1)> **不加粗** </script><!--"

export   default
  defineOperator({
  name: "sample",
  args: ["text", "number"],
  returns: "array",
  pure: true,
  tests: [
    { args: ["pairs", 0], returns: [] },
    { args: ["rows", 1], returns: [["第 1 行", 1, true, null]] }
  ],
  run(shape, count) {
    const make = {
      list: i => i === 1
        ? { text: MARKUP, children: ["子项", { text: "子项二", children: ["孙项"] }], render: { html: "<b>伪造</b>" } }
        : `第 ${i} 项`,
      rows: i => i === 2 ? [MARKUP, 2, false, null] : [`第 ${i} 行`, i, true, null],
      pairs: i => ({
        date: `D${i}`, text: i === 1 ? MARKUP : `事件 ${i}`,
        term: `T${i}`, def: i === 1 ? MARKUP : `定义 ${i}`,
        q: `Q${i}`, a: i === 1 ? MARKUP : `回答 ${i}`
      }),
      broken: () => 42
    }[shape]
    return Array.from({ length: count }, (_, index) => make(index + 1))
  }
})
