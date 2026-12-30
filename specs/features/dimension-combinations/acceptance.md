# Dimension order and combinations: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | Five dimensions | A journal line uses all five | It is posted, and each value can be read back | `TestManyDimensions`, user script 1 |
| 2 | Dimensions with and without a column number | They are listed | Numbered ones come first, in order | `TestManyDimensions` |
| 3 | A combination of two values, a group and a value, or two whole dimensions | A line has it, typed or through a default | It is refused, and both values are named | `TestCombinations`, `TestManyDimensions`, user script 2 |
| 4 | A posted journal | Its combination is added afterwards, and the journal is reversed | The reversal works. The same journal again is refused | `TestCombinations` |
| 5 | A combination with one dimension twice, the same pair twice, or a value of another dimension | It is saved | It is refused | `TestWrongCombinationsAreRefused` |
| 6 | A user limited to a branch | The user lists combinations | Those of other branches are not shown | `TestLimitedUserSeesOwnCombinations` |
| 7 | Two organisations | One uses the other's values, or posts what the other does not allow | Nothing is seen or changed | `TestCombinations`, `TestWrongCombinationsAreRefused` |
| 8 | A dimension without a column number | A journal is entered | It is hidden until it is needed | `journals.test.ts`, user script 1 |
| 9 | No dimensions | The user presses **Start with branch and activity** | Both are there as columns 1 and 2 | `setup.test.ts`, user script 1 |
| 10 | Every new address | It is called without a session or permission | It is refused | `TestEveryAddressChecksAccess` |
