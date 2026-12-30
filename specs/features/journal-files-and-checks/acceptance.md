# Journals from Excel, vouchers and more checks: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | A workbook made by Excel or another program | It is loaded | The lines appear with exact amounts, and nothing is saved | `journalLines.test.ts`, user script 1 |
| 2 | A workbook with mistakes, or another kind of file | It is loaded | The lines stay as they were, and each problem names its row | `journalLines.test.ts` |
| 3 | A posted journal | **Print** | A voucher without menus and buttons | User script 2 |
| 4 | A company that refuses dates after today | Someone posts or reverses with tomorrow's date | It is refused, in the time zone of the company. Today is fine | `TestNoFutureDates` |
| 5 | A posted journal with a reference | The same reference is typed, or a batch is checked | The page names the earlier journal, and posting is still possible | `TestReferenceUsedBefore`, `journals.test.ts` |
| 6 | A user limited to a branch | They type a reference of another branch | They learn nothing about it | `TestReferenceUsedBefore` |
| 7 | A saved draft, and a change in setup that forbids it | It is checked or posted | It is refused with the reason | `TestDraftIsCheckedAgain` |
| 8 | Another organisation | It reads the new table | Nothing is seen | `TestTenantsAreSeparate` |
| 9 | Two postings at the same moment with the same two new combinations of values, in opposite order | Both are saved | Neither fails | `TestNewSetsInOppositeOrder` |
