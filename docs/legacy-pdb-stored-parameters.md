# Legacy PDB stored-parameter corroboration

Use this opt-in observation on Oracle 12.1.0.2.0 when a direct PDB read
of GV$SPPARAMETER returned stored clauses with CON_ID 0. Keep that
documented result, including its unmodified CON_ID, SID, value and ordinal.
The existing effective and stored readers and PDB override evaluator retain
their contracts.

Collect the new observation on a caller-admitted SYS AS SYSDBA CDB$ROOT
lease for the same database and reporting member as the direct PDB lease.
The selector verifies a single-instance OPEN READ WRITE primary and an OPEN READ WRITE
PDB using database ID and unique name, reporting instance, exact PDB name,
CON_ID and CON_UID. It binds those values. The source table identifies the
PDB by UID. Its stored clauses have their own database selector, SID and
raw VALUE$. The root read exposes that provenance separately. The raw
cursor emits a scope row with NULL clause fields when the qualified PDB
has no matching clauses. An absent scope row is an unavailable scope.

Use CorroborateLegacyPDBStored only on two complete observations known
to represent the same configuration. It accepts a positive documented
direct-PDB clause group only when the exact selected root values agree
for all SIDs and ordinals of that name. A mismatch, reset, missing clause,
unknown format or missing observation leaves the finding unknown. The
evaluator makes no memory-only inference or SID precedence decision.
It recognizes exact integer text and single-quoted string/list encodings
with doubled quote escapes. An explicit empty quoted string matches
SQL NULL with ISSPECIFIED TRUE. Raw SQL NULL from the internal source
has no independently established active meaning. No root-only value
becomes a reported setting.

## Qualification

| Numeric family | Selection and evidence |
| --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2, 12.1.0.1 | Unsupported before SQL |
| 12.1.0.2.0 | Static shape and scope checks; exact native root statement passed as SYSDBA on a single-instance lab primary with an open disposable PDB and no SQL patch-history rows |
| 12.2.0.1, 18c, 19c, 21c, 23c/23ai, 26ai numeric 23 | No internal selector. Use the existing documented view and its separate qualification |

On the 12.1 fixture the internal table was visible in CDB$ROOT and
returned no target rows in the direct PDB even while wildcard, local and
dormant SID clauses existed in the root view. A stored-only value 734
remained distinct from the effective value 733. A separate explicit
clause equal to the root value remained visible. Scalar, list and
explicit-empty resets removed the tested internal entries. The documented
direct view preserved the ordered PLSQL_WARNINGS values and distinguished
an explicit empty PLSQL_CCFLAGS string from a reset placeholder. These
observations establish neither undocumented table stability nor reset
behavior on other patches, accounts, RAC populations or mounted databases.

Oracle describes the supported parameter scope and storage behavior in
[12.1 ALTER SYSTEM](https://docs.oracle.com/database/121/SQLRF/statements_2017.htm),
and documents the PDB UID in
[12.1 V$CONTAINERS](https://docs.oracle.com/database/121/REFRN/GUID-8865FE4F-C22F-4B04-BC21-A28FFFC92072.htm).
Oracle documents a separate privileged
[12.1 CREATE PFILE](https://docs.oracle.com/database/121/SQLRF/statements_6009.htm)
export to a server file. The internal table is not a public Oracle API.
