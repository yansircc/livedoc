package livedoc

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/dop251/goja"
)

// engine runs the embedded JavaScript at render time: the live language (the
// same evaluator readers get), diagram layout, and, when needed, KaTeX.
type engine struct {
	runtime *goja.Runtime
	katex   goja.Callable
}

func newEngine() (*engine, error) {
	e := &engine{runtime: goja.New()}
	e.runtime.SetMaxCallStackSize(5000)
	return e, e.load("engine.js")
}

func (e *engine) load(name string) error {
	script, err := assets.ReadFile("assets/" + name)
	if err != nil {
		return err
	}
	if _, err := e.runtime.RunScript(name, string(script)); err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	return nil
}

// call passes text in and decodes the JSON that comes back.
func (e *engine) call(function, input string, output any) error {
	run, ok := goja.AssertFunction(e.runtime.Get(function))
	if !ok {
		return fmt.Errorf("engine has no %s; rebuild it with make", function)
	}
	value, err := run(goja.Undefined(), e.runtime.ToValue(input))
	if err != nil {
		var overflow *goja.StackOverflowError
		if errors.As(err, &overflow) {
			return errors.New("an expression or diagram is nested too deeply")
		}
		return fmt.Errorf("engine: %w", err)
	}
	return json.Unmarshal([]byte(value.String()), output)
}

type sourceLine struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

type liveResult struct {
	Errors []struct {
		Line    int
		Message string
	}
	Program  string
	Values   []string
	Controls []string
}

func (e *engine) compileLive(blocks [][]sourceLine, bindings []*binding) (liveResult, error) {
	input := struct {
		Blocks   [][]sourceLine `json:"blocks"`
		Bindings []sourceLine   `json:"bindings"`
	}{blocks, make([]sourceLine, len(bindings))}
	for i, b := range bindings {
		input.Bindings[i] = sourceLine{b.line, b.text}
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return liveResult{}, err
	}
	var result liveResult
	return result, e.call("livedocCompile", string(encoded), &result)
}

// diagram returns markup, or a problem at a line offset into the source.
func (e *engine) diagram(source string) (html string, line int, problem string, err error) {
	var result struct {
		HTML  string
		Line  int
		Error string
	}
	err = e.call("livedocDiagram", source, &result)
	return result.HTML, result.Line, result.Error, err
}

// formula validates TeX and returns native MathML; readers need no math code.
func (e *engine) formula(tex string, display bool) (string, error) {
	if strings.TrimSpace(tex) == "" {
		return "", errors.New("the formula is empty")
	}
	if e.katex == nil {
		for _, name := range []string{"katex.min.js", "mhchem.min.js"} {
			if err := e.load(name); err != nil {
				return "", err
			}
		}
		render, ok := goja.AssertFunction(e.runtime.Get("katex").ToObject(e.runtime).Get("renderToString"))
		if !ok {
			return "", errors.New("KaTeX has no renderToString")
		}
		e.katex = render
	}
	value, err := e.katex(goja.Undefined(), e.runtime.ToValue(tex), e.runtime.ToValue(map[string]any{
		"displayMode": display, "output": "mathml", "throwOnError": true, "trust": false, "maxSize": 10, "maxExpand": 1000,
	}))
	if err != nil {
		var exception *goja.Exception
		if errors.As(err, &exception) {
			message := exception.Value().String()
			return "", errors.New(strings.TrimPrefix(message, "ParseError: KaTeX parse error: "))
		}
		return "", err
	}
	return value.String(), nil
}
