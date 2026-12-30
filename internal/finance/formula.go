package finance

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
)

const maxFormula = 1000

var (
	formulaToken = regexp.MustCompile(`^(?:[A-Z][A-Z0-9_]*|[0-9]{1,15}(?:\.[0-9]{1,6})?|[-+*/()])`)
	formulaSigns = strings.NewReplacer("−", "-", "–", "-", "×", "*", "÷", "/")
	// A result beyond this is blank. Otherwise rows that multiply each other could grow without end.
	tooLarge = decimal.New(1, 30)
)

// formula is a calculation with codes and numbers. It is a number, a code, or a sign with two sides.
type formula struct {
	sign        byte // 0 for a number or a code
	code        string
	number      decimal.Decimal
	left, right *formula
}

// readFormula accepts codes, numbers, + − × ÷ and brackets only. The error is for the user.
func readFormula(text string) (*formula, error) {
	if len(text) > maxFormula {
		return nil, fmt.Errorf("the formula is too long")
	}
	r := formulaReader{rest: strings.TrimSpace(strings.ToUpper(formulaSigns.Replace(text)))}
	if r.rest == "" {
		return nil, fmt.Errorf("the formula is empty")
	}
	f, err := r.sum()
	if err != nil {
		return nil, err
	}
	if r.rest != "" {
		return nil, r.unexpected()
	}
	return f, nil
}

type formulaReader struct{ rest string }

func (r *formulaReader) unexpected() error {
	if r.rest == "" {
		return fmt.Errorf("the formula ends too early")
	}
	place := []rune(r.rest)
	if len(place) > 20 {
		place = place[:20]
	}
	return fmt.Errorf("the formula cannot be read from “%s”. Use codes, numbers, + − × ÷ and brackets only", string(place))
}

func (r *formulaReader) next() string { return formulaToken.FindString(r.rest) }

func (r *formulaReader) take(token string) { r.rest = strings.TrimSpace(r.rest[len(token):]) }

func (r *formulaReader) sum() (*formula, error) { return r.chain("+-", r.product) }

func (r *formulaReader) product() (*formula, error) { return r.chain("*/", r.part) }

// chain reads parts with one of the signs between them, from left to right.
func (r *formulaReader) chain(signs string, part func() (*formula, error)) (*formula, error) {
	left, err := part()
	for err == nil {
		sign := r.next()
		if sign == "" || !strings.Contains(signs, sign) {
			return left, nil
		}
		r.take(sign)
		var right *formula
		right, err = part()
		left = &formula{sign: sign[0], left: left, right: right}
	}
	return nil, err
}

func (r *formulaReader) part() (*formula, error) {
	token := r.next()
	switch {
	case token == "(":
		r.take(token)
		inside, err := r.sum()
		if err != nil {
			return nil, err
		}
		if r.next() != ")" {
			return nil, r.unexpected()
		}
		r.take(")")
		return inside, nil
	case token == "-":
		r.take(token)
		of, err := r.part()
		return &formula{sign: '-', left: &formula{}, right: of}, err
	case token != "" && token[0] >= 'A' && token[0] <= 'Z':
		r.take(token)
		return &formula{code: token}, nil
	case token != "" && token[0] >= '0' && token[0] <= '9':
		number, err := decimal.NewFromString(token)
		r.take(token)
		return &formula{number: number}, err
	}
	return nil, r.unexpected()
}

// codes adds the codes in the formula to a list, each once.
func (f *formula) codes(list []string) []string {
	if f == nil {
		return list
	}
	if f.code != "" && !slices.Contains(list, f.code) {
		list = append(list, f.code)
	}
	return f.right.codes(f.left.codes(list))
}

// value calculates the formula. Nil is a blank: it comes from another blank, or from dividing by zero.
func (f *formula) value(of func(code string) *decimal.Decimal) *decimal.Decimal {
	if f.sign == 0 {
		if f.code != "" {
			return of(f.code)
		}
		return &f.number
	}
	left, right := f.left.value(of), f.right.value(of)
	if left == nil || right == nil {
		return nil
	}
	var out decimal.Decimal
	switch f.sign {
	case '+':
		out = left.Add(*right)
	case '-':
		out = left.Sub(*right)
	case '*':
		out = left.Mul(*right).Round(12)
	case '/':
		if right.IsZero() {
			return nil
		}
		out = left.DivRound(*right, 12)
	}
	if out.Abs().GreaterThan(tooLarge) {
		return nil
	}
	return &out
}
