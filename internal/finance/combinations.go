package finance

import (
	"slices"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// Combination is two values that may not be used together on one line. A group stands for
// everything inside it, and an empty value for any value of the dimension.
type Combination struct {
	ID                int32  `json:"id"`
	FirstDimensionID  int32  `json:"firstDimensionId"`
	FirstValueID      *int32 `json:"firstValueId"`
	SecondDimensionID int32  `json:"secondDimensionId"`
	SecondValueID     *int32 `json:"secondValueId"`
}

const usedInCombination = "A combination that is not allowed uses this value. Remove that combination first."

// Combinations lists what may not be used together, as far as the user may see the dimensions and values.
func Combinations(s *access.Session) ([]Combination, error) {
	dimensions, err := Dimensions(s)
	if err != nil {
		return nil, err
	}
	rows, err := queries(s).ListCombinations(s.Context())
	if err != nil {
		return nil, err
	}
	seen := func(dimension int32, value *int32) bool {
		return slices.ContainsFunc(dimensions, func(d Dimension) bool {
			return d.ID == dimension && (value == nil || slices.ContainsFunc(d.Values, func(v Value) bool { return v.ID == *value }))
		})
	}
	list := []Combination{}
	for _, r := range rows {
		if seen(r.FirstDimensionID, r.FirstValueID) && seen(r.SecondDimensionID, r.SecondValueID) {
			list = append(list, Combination{r.CombinationID, r.FirstDimensionID, r.FirstValueID, r.SecondDimensionID, r.SecondValueID})
		}
	}
	return list, nil
}

// AddCombination stops two values from being used together. Lines that are already posted stay.
func AddCombination(s *access.Session, c Combination) error {
	if c.FirstDimensionID == c.SecondDimensionID {
		return access.Refuse(access.Invalid, "Choose two different dimensions. A line never has two values of one dimension.")
	}
	if c.FirstDimensionID > c.SecondDimensionID { // the table has each pair in one order only
		c.FirstDimensionID, c.FirstValueID, c.SecondDimensionID, c.SecondValueID = c.SecondDimensionID, c.SecondValueID, c.FirstDimensionID, c.FirstValueID
	}
	err := queries(s).AddCombination(s.Context(), financedb.AddCombinationParams{FirstDimensionID: c.FirstDimensionID,
		FirstValueID: c.FirstValueID, SecondDimensionID: c.SecondDimensionID, SecondValueID: c.SecondValueID})
	if err != nil {
		const dimension, value = "This dimension does not exist.", "Choose a value of this dimension."
		return explain(err, map[string]string{
			"dimension_combinations_once":         "This combination is already in the list.",
			"dimension_combinations_first":        dimension,
			"dimension_combinations_second":       dimension,
			"dimension_combinations_first_value":  value,
			"dimension_combinations_second_value": value,
		})
	}
	return recordCombination(s, "dimension_combination.added", c)
}

// RemoveCombination allows two values to be used together again.
func RemoveCombination(s *access.Session, id int32) error {
	r, err := queries(s).DeleteCombination(s.Context(), id)
	if err != nil {
		return explainRemoval(err, "combination", nil)
	}
	return recordCombination(s, "dimension_combination.removed", Combination{id, r.FirstDimensionID, r.FirstValueID, r.SecondDimensionID, r.SecondValueID})
}

func recordCombination(s *access.Session, action string, c Combination) error {
	q := queries(s)
	dimensions, err := q.ListDimensions(s.Context())
	if err != nil {
		return err
	}
	values, err := q.ListValues(s.Context())
	if err != nil {
		return err
	}
	name := func(dimension int32, value *int32) (text string) {
		for _, d := range dimensions {
			if d.DimensionID == dimension {
				text = d.Code
			}
		}
		if value == nil {
			return "any " + text
		}
		for _, v := range values {
			if v.ValueID == *value {
				text += " " + v.Code
			}
		}
		return text
	}
	return s.Record(action, "%s with %s", name(c.FirstDimensionID, c.FirstValueID), name(c.SecondDimensionID, c.SecondValueID))
}
