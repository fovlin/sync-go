package opt

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Value is a registered option. TakesValue reports whether the option consumes
// the next argument. Parse calls Set with the option's text when it appears;
// a bare switch receives "true".
type Value interface {
	TakesValue() bool
	Set(string) error
}

type stringValue struct {
	value *string
}

type boolValue struct {
	value *bool
}

// intValue parses an int option.
type intValue struct {
	value *int
}

// uintValue parses a uint option.
type uintValue struct {
	value *uint
}

// float64Value parses a float64 option.
type float64Value struct {
	value *float64
}

func (v stringValue) Set(text string) error {
	*v.value = text
	return nil
}

func (v boolValue) Set(text string) error {
	enabled, err := strconv.ParseBool(text)
	if err != nil {
		return err
	}
	*v.value = enabled
	return nil
}

func (v intValue) Set(text string) error {
	number, err := strconv.Atoi(text)
	if err != nil {
		return err
	}
	*v.value = number
	return nil
}

func (v uintValue) Set(text string) error {
	number, err := strconv.ParseUint(text, 10, 0)
	if err != nil {
		return err
	}
	*v.value = uint(number)
	return nil
}

func (v float64Value) Set(text string) error {
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return err
	}
	*v.value = number
	return nil
}

func (v stringValue) TakesValue() bool {
	return true
}

func (v boolValue) TakesValue() bool {
	return false
}

func (v intValue) TakesValue() bool {
	return true
}

func (v uintValue) TakesValue() bool {
	return true
}

func (v float64Value) TakesValue() bool {
	return true
}

// Parser holds one independent option table. Separate parsers share no state,
// so a program can parse global options and subcommand options in the same
// process, or reuse a parser for every line of a REPL.
type Parser struct {
	options   map[string]Value
	callbacks []func()
	args      []string
	seen      map[string]bool
}

func New() *Parser {
	return &Parser{
		options: make(map[string]Value),
		seen:    make(map[string]bool),
	}
}

func (p *Parser) register(name string, value Value) {
	if _, ok := p.options[name]; ok {
		panic("duplicate registration parameter: " + name)
	}
	p.options[name] = value
}

func (p *Parser) StringVar(v *string, shortName string, longName string, defaultValue string) {
	if len(shortName) != 0 {
		p.ShortStringVar(v, shortName, defaultValue)
	}
	if len(longName) != 0 {
		p.LongStringVar(v, longName, defaultValue)
	}
}

func (p *Parser) ShortStringVar(v *string, name string, defaultValue string) {
	if len(name) != 1 {
		panic("the length of the short parameter name must be equal to 1")
	}
	*v = defaultValue
	p.register("-"+name, stringValue{value: v})
}

func (p *Parser) LongStringVar(v *string, name string, defaultValue string) {
	if len(name) == 0 {
		panic("the length of the long parameter name must be greater than 0")
	}
	*v = defaultValue
	p.register("--"+name, stringValue{value: v})
}

func (p *Parser) BoolSwitch(v *bool, shortName string, longName string) {
	if len(shortName) != 0 {
		p.ShortBoolSwitch(v, shortName)
	}
	if len(longName) != 0 {
		p.LongBoolSwitch(v, longName)
	}
}

func (p *Parser) ShortBoolSwitch(v *bool, name string) {
	if len(name) != 1 {
		panic("the length of the short parameter name must be equal to 1")
	}
	p.register("-"+name, boolValue{value: v})
}

func (p *Parser) LongBoolSwitch(v *bool, name string) {
	if len(name) == 0 {
		panic("the length of the long parameter name must be greater than 0")
	}
	p.register("--"+name, boolValue{value: v})
}

// registerValue adds value under its short and long names.
func (p *Parser) registerValue(value Value, shortName string, longName string) {
	if shortName != "" {
		if len(shortName) != 1 {
			panic("the length of the short parameter name must be equal to 1")
		}
		p.register("-"+shortName, value)
	}
	if longName != "" {
		p.register("--"+longName, value)
	}
}

// IntVar registers an int option.
func (p *Parser) IntVar(v *int, shortName string, longName string, defaultValue int) {
	*v = defaultValue
	p.registerValue(intValue{value: v}, shortName, longName)
}

// UintVar registers a uint option.
func (p *Parser) UintVar(v *uint, shortName string, longName string, defaultValue uint) {
	*v = defaultValue
	p.registerValue(uintValue{value: v}, shortName, longName)
}

// Float64Var registers a float64 option.
func (p *Parser) Float64Var(v *float64, shortName string, longName string, defaultValue float64) {
	*v = defaultValue
	p.registerValue(float64Value{value: v}, shortName, longName)
}

func (p *Parser) BoolFunc(shortName string, longName string, function func()) {
	var boolValue bool
	if shortName != "" {
		p.ShortBoolSwitch(&boolValue, shortName)
	}
	if longName != "" {
		p.LongBoolSwitch(&boolValue, longName)
	}
	p.callbacks = append(p.callbacks, func() {
		if boolValue {
			function()
		}
	})
}

func (p *Parser) ShortBoolFunc(shortName string, function func()) {
	p.BoolFunc(shortName, "", function)
}

func (p *Parser) LongBoolFunc(longName string, function func()) {
	p.BoolFunc("", longName, function)
}

// Parse reads args, which does not include the program name. Positional
// arguments are kept in Args in their original order; options may appear
// before, between or after them. A "--" ends option parsing and keeps every
// following argument positional. Registered BoolFunc callbacks run after a
// successful scan.
func (p *Parser) Parse(args []string) error {
	p.args = nil
	p.seen = make(map[string]bool)
	if err := p.scan(args); err != nil {
		return err
	}
	for _, callback := range p.callbacks {
		callback()
	}
	return nil
}

// Args returns the positional arguments of the last successful Parse.
func (p *Parser) Args() []string {
	return p.args
}

// Seen reports whether a spelling was present in the last successful Parse.
// The name includes its dashes, for example "--port" or "-p".
func (p *Parser) Seen(name string) bool {
	return p.seen[name]
}

// scan walks the argument list from left to right. Options may be
// interspersed with positional arguments, and "--" ends option parsing.
func (p *Parser) scan(args []string) error {
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]

		switch {
		case arg == "--":
			p.args = append(p.args, args...)
			return nil
		case strings.HasPrefix(arg, "--"):
			rest, err := p.longOption(args, arg)
			if err != nil {
				return err
			}
			args = rest
		case strings.HasPrefix(arg, "-") && arg != "-":
			rest, err := p.shortOptions(args, arg)
			if err != nil {
				return err
			}
			args = rest
		default:
			p.args = append(p.args, arg)
		}
	}
	return nil
}

// longOption parses one "--name" or "--name=value" and returns the arguments
// left after consuming the option and, if needed, its value.
func (p *Parser) longOption(rest []string, arg string) ([]string, error) {
	name, value, inline := strings.Cut(arg, "=")
	option, ok := p.options[name]
	if !ok {
		return nil, fmt.Errorf("unknown option: %s", name)
	}
	p.seen[name] = true

	switch {
	case !option.TakesValue():
		text := "true"
		if inline {
			text = value
		}
		if err := option.Set(text); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	case inline:
		if err := option.Set(value); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	default:
		if len(rest) == 0 {
			return nil, fmt.Errorf("missing value for %s", name)
		}
		if err := option.Set(rest[0]); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		return rest[1:], nil
	}
	return rest, nil
}

// shortOptions parses a cluster such as "-abc". A value option ends the
// cluster: "-p8080" and "-p 8080" both set p to "8080".
func (p *Parser) shortOptions(rest []string, arg string) ([]string, error) {
	cluster := arg[1:]
	for index := 0; index < len(cluster); index++ {
		name := "-" + cluster[index:index+1]
		option, ok := p.options[name]
		if !ok {
			return nil, fmt.Errorf("unknown option: %s", name)
		}
		p.seen[name] = true

		if !option.TakesValue() {
			if err := option.Set("true"); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			continue
		}

		value := cluster[index+1:]
		if value == "" {
			if len(rest) == 0 {
				return nil, fmt.Errorf("missing value for %s", name)
			}
			value = rest[0]
			rest = rest[1:]
		}
		if err := option.Set(value); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		return rest, nil
	}
	return rest, nil
}

// ParseLine splits a command line into arguments. Single and double quotes
// group words, and a backslash escapes the next character outside single
// quotes.
func ParseLine(cmd string) []string {
	var (
		args    []string
		current strings.Builder
		quote   rune
		escaped bool
	)
	flush := func() {
		if current.Len() > 0 {
			args = append(args, current.String())
			current.Reset()
		}
	}

	for _, char := range cmd {
		switch {
		case escaped:
			current.WriteRune(char)
			escaped = false
		case char == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if char == quote {
				quote = 0
			} else {
				current.WriteRune(char)
			}
		case char == '"' || char == '\'':
			quote = char
		case char == ' ' || char == '\t':
			flush()
		default:
			current.WriteRune(char)
		}
	}

	flush()
	return args
}

var defaultParser = New()

// Options is the option table of the default parser used by the package-level
// functions. Parse clears it after a successful run.
var Options = defaultParser.options

func StringVar(v *string, shortName string, longName string, defaultValue string) {
	defaultParser.StringVar(v, shortName, longName, defaultValue)
}

func ShortStringVar(v *string, name string, defaultValue string) {
	defaultParser.ShortStringVar(v, name, defaultValue)
}

func LongStringVar(v *string, name string, defaultValue string) {
	defaultParser.LongStringVar(v, name, defaultValue)
}

func BoolSwitch(v *bool, shortName string, longName string) {
	defaultParser.BoolSwitch(v, shortName, longName)
}

func ShortBoolSwitch(v *bool, name string) {
	defaultParser.ShortBoolSwitch(v, name)
}

func LongBoolSwitch(v *bool, name string) {
	defaultParser.LongBoolSwitch(v, name)
}

func BoolFunc(shortName string, longName string, function func()) {
	defaultParser.BoolFunc(shortName, longName, function)
}

func ShortBoolFunc(shortName string, function func()) {
	defaultParser.ShortBoolFunc(shortName, function)
}

func LongBoolFunc(longName string, function func()) {
	defaultParser.LongBoolFunc(longName, function)
}

func IntVar(v *int, shortName string, longName string, defaultValue int) {
	defaultParser.IntVar(v, shortName, longName, defaultValue)
}

func UintVar(v *uint, shortName string, longName string, defaultValue uint) {
	defaultParser.UintVar(v, shortName, longName, defaultValue)
}

func Float64Var(v *float64, shortName string, longName string, defaultValue float64) {
	defaultParser.Float64Var(v, shortName, longName, defaultValue)
}

// Parse parses os.Args with the default parser. Registration and callbacks are
// cleared afterwards, so the package-level API can be used again in the same
// process. Code that parses more than one option table should use a Parser.
func Parse() error {
	if err := defaultParser.Parse(os.Args[1:]); err != nil {
		return err
	}
	clear(Options)
	defaultParser.callbacks = nil
	return nil
}

func Args() []string {
	return defaultParser.Args()
}

// Seen reports whether a spelling was present in the last successful Parse.
func Seen(name string) bool {
	return defaultParser.Seen(name)
}
