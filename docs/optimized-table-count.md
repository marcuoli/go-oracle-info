# Exact table counts with optional access hints

`objects.ReadOptimizedTableCount` uses a single caller-admitted ordinary table and
one connection. A zero parallel degree runs the existing optimizer-directed
exact count immediately. A positive degree explicitly requests a parallel hint.
The caller owns workload admission, the session deadline and the intended
consistent read scope for the count.

A positive degree first looks up the exact owner and table in the connected
dictionary using binary comparisons and bound values. A visible validated,
enabled and nondeferrable primary key can support `INDEX_FFS` when its backing
index is normal, valid, visible, nonpartitioned and has a safely rendered name.
A verified ordinary heap table with no eligible visible primary-key index
requests `FULL` and the degree. Unknown metadata uses the optimizer path.
The result records the requested strategy, dictionary completion and the
selected index identity when applicable. These observations do not establish
Oracle's actual execution plan.

The native comparison on Oracle 19.3 returned equal counts for all
variants. After a warm-up, three measurements for HR.EMPLOYEES (107 rows)
gave medians of 0.51 ms for the optimizer, 7.31 ms for PK `INDEX_FFS` with
degree 8 and 8.16 ms for `FULL` with degree 8. SOE.LOGON (23,830 rows, no PK)
gave 1.59 ms for the optimizer and 9.91 ms for `FULL` with degree 8. The
comparison used direct SQL. The measurements do not establish a size crossover.

| Numeric release | Optimized API selector | Native SDK qualification |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2, 12.1, 12.2, 18 | Unsupported before fact SQL, matching the existing typed count gate | Outside this contract |
| 19, 21 and numeric 23, including 26ai | Connected dictionary and canonical exact count | Oracle 19.3 and 19.33 direct PDBs, see below |

Oracle references for the 19c metadata are [ALL_TABLES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TABLES.html),
[ALL_CONSTRAINTS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_CONSTRAINTS.html)
and [ALL_INDEXES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_INDEXES.html).
The same fields are documented for 21c, numeric 23 and 26ai. The
[SQL hint reference](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/Comments.html)
describes hint syntax and when Oracle can ignore hints.

A read-only application preview subsequently exercised the SDK on Oracle 19.3
and 19.33 PDBs. Both endpoints returned 107 rows for HR.EMPLOYEES and selected
the visible PK backing index with an explicit degree of 8. Both returned
23,830 rows for SOE.LOGON and requested a full table scan with degree 8.
These are matched exact counts and requested strategies. The SDK preview
did not establish the execution plans Oracle used for those requests.
