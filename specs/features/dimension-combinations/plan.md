# Dimension order and combinations: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00009_dimension_combinations.sql` | Column `dimensions.column_no`, table `dimension_combinations`, and the check in `get_dimension_set` |
| `internal/finance` | `combinations.go`, the column number in `dimensions.go`, and the words for the refusal in `posting.go` |
| `internal/server` | Three addresses under `/api/dimension-combinations` |
| `web` | **Dimensions** page, and the columns and checks of **New journal** |

## How it works

- **The check is in `get_dimension_set`**, the only way to get a set for new lines, so every module that posts passes it. `reverse_batch` uses the sets that were posted, so it does not.
- **The refusal has no line number**, because that function does not know the line. It names both values, and the journal page names the line before posting.
- **A combination is one row** with the lower dimension number first, so that the same pair cannot be there twice.

## Slices

1. Migration and database tests
2. Addresses and their tests
3. Pages and their tests, then a real browser

## Risks

- **A combination added while someone posts** may miss that one posting. The next one is refused.
