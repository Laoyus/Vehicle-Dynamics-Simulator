package solver

import (
	"fmt"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/stdlib"
)

// TengoSolver adapts a user-uploaded Tengo script to the Solver interface.
// The script must expose three string variables and two functions:
//
//	solver_id          string  – unique identifier
//	solver_name        string  – human-readable name
//	solver_description string  – short description
//
//	input_schema()  → object  – returns parameter schema map
//	solve(params)   → object  – runs computation; must return { results: {}, warnings: [] }
//
// The sandbox allows only the stdlib modules listed in allowedModules.
type TengoSolver struct {
	id          string
	name        string
	description string
	scriptBytes []byte
	schema      map[string]FieldSchema
	timeout     time.Duration
}

// allowedModules is the whitelist of Tengo stdlib modules available to scripts.
// "os", "exec" and similar are intentionally excluded for sandboxing.
var allowedModules = []string{
	"math",
	"text",
	"fmt",
	"json",
}

// NewTengoSolver compiles and introspects a Tengo script, returning a ready
// TengoSolver or an error if the script is invalid or missing required exports.
func NewTengoSolver(scriptBytes []byte, timeout time.Duration) (*TengoSolver, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	ts := &TengoSolver{
		scriptBytes: scriptBytes,
		timeout:     timeout,
	}

	// --- Phase 1: extract metadata (id, name, description) ---
	meta, err := ts.runScript(nil)
	if err != nil {
		return nil, fmt.Errorf("tengo script compilation/execution error: %w", err)
	}

	id, ok := tengoString(meta, "solver_id")
	if !ok || id == "" {
		return nil, fmt.Errorf("tengo script must define a non-empty string 'solver_id'")
	}
	name, _ := tengoString(meta, "solver_name")
	desc, _ := tengoString(meta, "solver_description")

	ts.id = id
	ts.name = name
	ts.description = desc

	// --- Phase 2: extract input schema via input_schema() ---
	schemaRaw, err := ts.callFunc(meta, "input_schema", nil)
	if err != nil {
		return nil, fmt.Errorf("tengo script must export function 'input_schema': %w", err)
	}
	ts.schema = parseSchemaFromTengo(schemaRaw)

	return ts, nil
}

// --- Solver interface implementation ---

func (ts *TengoSolver) ID() string                          { return ts.id }
func (ts *TengoSolver) Name() string                        { return ts.name }
func (ts *TengoSolver) Description() string                 { return ts.description }
func (ts *TengoSolver) InputSchema() map[string]FieldSchema { return ts.schema }

func (ts *TengoSolver) Solve(input SolveInput) (SolveOutput, error) {
	out := SolveOutput{
		Results:  make(map[string]interface{}),
		Metadata: map[string]string{"solver": ts.id, "engine": "tengo"},
	}

	// Build a Tengo-compatible params map
	tengoParams := goMapToTengo(input.Parameters)

	vars, err := ts.runScript(nil)
	if err != nil {
		return out, fmt.Errorf("script run error: %w", err)
	}

	result, err := ts.callFunc(vars, "solve", tengoParams)
	if err != nil {
		return out, fmt.Errorf("solve() error: %w", err)
	}

	resultMap, ok := result.(*tengo.Map)
	if !ok {
		return out, fmt.Errorf("solve() must return a map object")
	}

	// Extract results
	if r, ok := resultMap.Value["results"]; ok {
		if rm, ok := r.(*tengo.Map); ok {
			out.Results = tengoMapToGo(rm)
		}
	}

	// Extract warnings (optional)
	if w, ok := resultMap.Value["warnings"]; ok {
		if wa, ok := w.(*tengo.Array); ok {
			for _, item := range wa.Value {
				if s, ok := item.(*tengo.String); ok {
					out.Warnings = append(out.Warnings, s.Value)
				}
			}
		}
	}

	return out, nil
}

// --- internal helpers ---

// runScript executes the script top-level and returns the exported variable map.
func (ts *TengoSolver) runScript(extraVars map[string]interface{}) (map[string]tengo.Object, error) {
	s := tengo.NewScript(ts.scriptBytes)

	// Inject whitelisted stdlib modules only
	mods := stdlib.GetModuleMap(allowedModules...)
	s.SetImports(mods)

	// Inject any extra variables
	for k, v := range extraVars {
		if err := s.Add(k, v); err != nil {
			return nil, err
		}
	}

	s.SetMaxAllocs(1 << 20) // 1M object allocations max

	compiled, err := s.Compile()
	if err != nil {
		return nil, err
	}

	// Run with timeout via a goroutine + channel
	errCh := make(chan error, 1)
	go func() {
		errCh <- compiled.Run()
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return nil, err
		}
	case <-time.After(ts.timeout):
		return nil, fmt.Errorf("tengo script exceeded timeout of %s", ts.timeout)
	}

	vars := compiled.GetAll()
	result := make(map[string]tengo.Object, len(vars))
	for _, v := range vars {
		obj, ok := v.Value().(tengo.Object)
		if !ok {
			return nil, fmt.Errorf("variable %s is not a valid tengo.Object", v.Name())
		}
		result[v.Name()] = obj
	}
	return result, nil
}

// callFunc calls a Tengo function stored in vars[funcName], passing arg (may be nil).
func (ts *TengoSolver) callFunc(
	vars map[string]tengo.Object,
	funcName string,
	arg tengo.Object,
) (tengo.Object, error) {
	fn, ok := vars[funcName]
	if !ok {
		return nil, fmt.Errorf("function '%s' not found in script", funcName)
	}
	callable, ok := fn.(*tengo.CompiledFunction)
	if !ok {
		return nil, fmt.Errorf("'%s' is not a function", funcName)
	}

	var args []tengo.Object
	if arg != nil {
		args = []tengo.Object{arg}
	}

	ret, err := callable.Call(args...)
	if err != nil {
		return nil, err
	}
	if ret == nil {
		return tengo.UndefinedValue, nil
	}
	return ret, nil
}

// --- type conversion helpers ---

func tengoString(vars map[string]tengo.Object, key string) (string, bool) {
	v, ok := vars[key]
	if !ok {
		return "", false
	}
	s, ok := v.(*tengo.String)
	if !ok {
		return "", false
	}
	return s.Value, true
}

func goMapToTengo(m map[string]interface{}) *tengo.Map {
	obj := &tengo.Map{Value: make(map[string]tengo.Object)}
	for k, v := range m {
		obj.Value[k] = goValueToTengo(v)
	}
	return obj
}

func goValueToTengo(v interface{}) tengo.Object {
	switch t := v.(type) {
	case float64:
		return &tengo.Float{Value: t}
	case int:
		return &tengo.Int{Value: int64(t)}
	case int64:
		return &tengo.Int{Value: t}
	case string:
		return &tengo.String{Value: t}
	case bool:
		if t {
			return tengo.TrueValue
		}
		return tengo.FalseValue
	case map[string]interface{}:
		return goMapToTengo(t)
	default:
		return tengo.UndefinedValue
	}
}

func tengoMapToGo(m *tengo.Map) map[string]interface{} {
	out := make(map[string]interface{}, len(m.Value))
	for k, v := range m.Value {
		out[k] = tengoObjectToGo(v)
	}
	return out
}

func tengoObjectToGo(v tengo.Object) interface{} {
	switch t := v.(type) {
	case *tengo.Float:
		return t.Value
	case *tengo.Int:
		return t.Value
	case *tengo.String:
		return t.Value
	case *tengo.Bool:
		return !t.IsFalsy()
	case *tengo.Map:
		return tengoMapToGo(t)
	case *tengo.Array:
		arr := make([]interface{}, len(t.Value))
		for i, item := range t.Value {
			arr[i] = tengoObjectToGo(item)
		}
		return arr
	default:
		return nil
	}
}

func parseSchemaFromTengo(obj tengo.Object) map[string]FieldSchema {
	schema := make(map[string]FieldSchema)
	m, ok := obj.(*tengo.Map)
	if !ok {
		return schema
	}
	for fieldName, fieldVal := range m.Value {
		fm, ok := fieldVal.(*tengo.Map)
		if !ok {
			continue
		}
		fs := FieldSchema{}
		if v, ok := fm.Value["type"].(*tengo.String); ok {
			fs.Type = v.Value
		}
		if v, ok := fm.Value["label"].(*tengo.String); ok {
			fs.Label = v.Value
		}
		if v, ok := fm.Value["unit"].(*tengo.String); ok {
			fs.Unit = v.Value
		}
		if v, ok := fm.Value["description"].(*tengo.String); ok {
			fs.Description = v.Value
		}
		if v, ok := fm.Value["required"].(*tengo.Bool); ok {
			fs.Required = !v.IsFalsy()
		}
		if v, ok := fm.Value["default"].(*tengo.Float); ok {
			fs.Default = v.Value
		}
		schema[fieldName] = fs
	}
	return schema
}
