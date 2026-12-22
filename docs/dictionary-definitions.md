# Selected dictionary definitions

Use these readers on an admitted connection to the intended Oracle database,
container and edition. The SQL consists of dictionary SELECTs. The reader
does not call DBMS_METADATA, execute stored source or switch session context.
Use the same definition source on both sides of a comparison.

- **Program source** uses DBA_SOURCE and DBA_OBJECTS. Supply one exact owner,
  name and dictionary type. Specifications and bodies are independent
  selections. Read the original line text in order, retaining SQL NULL and
  line endings. A server row count, consecutive line numbers and UCS4 lengths
  detect missing tails and truncated VARCHAR2 text. Wrapped source remains
  opaque text. Keep the retrieved source private.
- **View definition** uses DBA_VIEWS.TEXT as a native LONG and checks the
  dictionary TEXT_LENGTH against the delivered bytes. The driver must return
  the entire LONG as text. AL32UTF8 and US7ASCII have a direct byte-count check
  with UTF-8 transport. Other database character sets have no checked
  conversion in this reader. A shortened prefix fails the read. A typed or
  object view requiring separate type/OID clauses is unsupported. The original
  BEQUEATH, EDITIONING_VIEW, READ_ONLY, DEFAULT_COLLATION and container flags
  accompany the body. SQL NULL text with a zero or NULL length stays SQL NULL.
- **Visible view columns** uses DBA_TAB_COLUMNS and the same exact view
  selection. Use the returned column IDs, names and collations alongside the
  query text. The query selects non-NULL COLUMN_ID in ordinal order and checks
  the complete row count. Columns with no visible ordinal are outside this
  contract. A view can declare aliases outside its stored query text.

Call ReadProgramSource, ReadViewDefinition and ReadViewColumns for buffered
results in package objects. Each has Statement, Decode, Rows and JSON forms.
The selection always binds the exact owner and name. The result keeps the
object ID, Oracle status, actual object edition, observing session edition,
editionable flag, container ID and dictionary origin. Provide the expected
object ID, container and edition from a previous selected identity if
available. The same lease and identity should be used for body and column
reads. A sequence of separate reads does not establish one Oracle snapshot.

The dictionary origin must equal the executing container. In particular,
Oracle only warrants DBA_VIEWS.TEXT from its origin container. An inherited
row from a different container returns ErrDefinitionOrigin. A complete empty
read only describes the admitted dictionary visibility. A denied query,
inconsistent identity, truncated value, canceled read or budget failure
returns no successful prefix. Pure Decode does not certify cursor completion.
Borrowed Rows leaves iteration, validation and Close with the caller. JSON
owns and validates its complete cursor before encoding. The captured source
and its output names are private data. Use static references and diagnostics
in logs.

## Release and execution scope

| Numeric Oracle release | Program source | View definition and visible columns |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2 | Unsupported before SQL. | Unsupported before SQL. |
| 12.1 | Exact scoped dictionary projection. | Unsupported before SQL. The selected collation and container attributes require 12.2. |
| 12.2, 18, 19, 21 and 23 (including numeric 23.26 for 26ai) | Exact scoped dictionary projection. | Exact scoped dictionary projections. |
| Unrecognized numeric releases | Unsupported before SQL. | Unsupported before SQL. |

Static fixtures cover 19c and numeric 23.26, full LONG values over 4,000 bytes,
truncated content, ordered aliases, origin rejection, nullable attributes,
row budgets and terminal cursor failures. Native access and faithful full LONG
transport require independent qualification for each Oracle release, driver,
login, container and OPEN role. The SELECT contract admits an OPEN read-only
standby under the same connected-container restrictions. There is no claim
for MOUNTED sessions, inherited foreign-origin view text, or a particular
managed-service account's dictionary access.

Read-only native qualification on an OPEN 19.3 primary and an OPEN 19.33
physical standby with apply returned complete source for selected procedures,
a package specification and a package body. Both endpoints returned checked
AL32UTF8 view text and ordered aliases for three selected views. The native
views were shorter than 4,000 bytes and used ASCII text. Larger and multibyte
LONG cases have static fixtures only. Earlier release selection is verified
statically and through the Oracle references.

Oracle references for the selected fields and source behavior

- [12.1 ALL_SOURCE](https://docs.oracle.com/database/121/REFRN/GUID-FD480C9E-F8DB-40DF-A04D-65765C45EA2F.htm)
- [12.2 ALL_VIEWS](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/ALL_VIEWS.html)
- [19c ALL_SOURCE](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_SOURCE.html)
- [19c ALL_VIEWS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_VIEWS.html)
- [19c ALL_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_OBJECTS.html)
- [19c ALL_TAB_COLUMNS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_COLUMNS.html)
- [19c LENGTH](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/LENGTH.html)
- [21c ALL_VIEWS](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/ALL_VIEWS.html)
- [23ai ALL_VIEWS](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/ALL_VIEWS.html)
