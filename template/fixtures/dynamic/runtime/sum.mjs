export default defineOperator({
  name: "sum",
  args: ["number", "number"],
  returns: "number",
  pure: true,
  tests: [{ args: [1, 2], returns: 3 }],
  run: (a, b) => a + b
})
