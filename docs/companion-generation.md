# Collection companions and migration

## One fact, one source policy

Call the typed reader when the goal is an answer. The SDK owns version,
capability, OS and scope checks and any safe fallback. The application owns
admission, permissions, endpoints and presentation. Document each alternative
with the exact condition that permits it, the evidence it provides and when to
stop. Test success, eligible absence, refusal, cancellation and cleanup failure.

| Question | SDK entry point | Decision |
| --- | --- | --- |
| Where is this member's Oracle Home? | `Client.OracleHome` or `identity.ReadOracleHome` | [Context, environment, then labeled inference](oracle-home.md). Use `Client.OracleHomeJSON` for the resolved result. |
| What memory target applies? | `memory.Collect` | A successful missing or NULL connected PDB primary observation can qualify for the guarded effective ADB source on 18+. Keep the original evidence. |
| What is stored for restart? | SPFILE reader | A live instance or session setting cannot establish a stored clause. Keep the result unavailable if the file evidence is missing. |

Rows APIs expose one actual cursor. Their generated companions independently
consume that selection. They cannot combine multiple cursors or procedural OUT
binds. Resolved properties, computed findings and other non-cursor results
keep their own typed encoders. Never synthesize rows to fit a property.

## Adding a collection

Keep SQL, schema, selection, decoder and the native method together. Add a
directive immediately above the exported native function, as in redo/groups.go.

```go
//oracleinfo:json GroupsJSON validate readJSON plan decodeGroups plan
func GroupsRows(ctx context.Context, q rowset.Queryer, selectionOptions LogOptions) (*sql.Rows, error) {
    // Select the plan here, then return the native query.
}
```

The illustrative body above omits the implementation. Use the actual function
as the template. Keep the selection prefix free of I/O. Put cursor creation
at the terminal return or use a dedicated opener. Keep limits last.

| Recipe | Use |
| --- | --- |
| `validate executor plan decoder [args...]` | Validate the complete result through a typed decoder. |
| `check executor plan validator` | Use a validator that returns only an error. |
| `execute encoder [args...]` | Pass selected inputs to a domain JSON executor. |
| `opener encoder` | Supply the native function as a lazy cursor opener to the domain encoder. |
| `forward` | Forward a Rows delegate to its JSON companion. |
| `client [encoder]` | Resolve optional client limits and delegate. |

Use the session rowset implementation for budgets, completion and cursor
ownership. No JSON may escape on a scan, close, cancellation or validation
failure. Add tests for the actual wire schema, NULLs and terminal failures.
Treat private datasets, including CloudIdentityDocumentJSON, as sensitive.

Run from the module root with the configured Go toolchain.

```sh
go generate .
go run ./internal/companiongen -check
go run ./scripts/api_reference.go
go run ./scripts/api_reference.go -check
go test ./...
```

Commit the generated zz_json_generated.go files and API reference. The
generator test detects missing directives and stale output.

## Migration

These changes break source compatibility with v0.102.0.

* Replace positional filters with the named options type on the canonical
  selector, decoder, Rows and JSON functions. Drop the redundant WithOptions
  suffix for merged overloads. For JSONForRelease pass version before limits.
* Use Inventory as the fact name in users, networkacl, sequences, triggers,
  directories and dblinks. Use Object in metadata and Info in passwordfile.
  For example, use users.ReadInventory and users.InventoryRows.
* Use instances.Inventory, services.Definitions, registry.Components and
  memory.Parameter as the family names. See the [exact signatures](api-reference.md).
* Move database.SGAAllocated and PGAAllocated families and storage.SGAComponents
  to memory. Move database.DatafileSize to storage and database.Storage to
  storage.FileNames. Use the owning package's options, provenance and errors.
* Call Client.InvalidObjects with an owner slice. Use the direct cursor methods
  for GoldenGate extracts, replicats, administrators, heartbeats and heartbeat
  lag. Use GoldenGateHeartbeatCatalogJSON for the catalog dataset.
* Use identity.OracleHomeJSON for the raw SQL dataset. The Client distinguishes
  OracleHomeRowsJSON (dataset) from OracleHomeJSON (resolved observation).

Use HiddenCatalogOptions for the HiddenCatalogWithSessionDefault statement, decoder, rows and JSON companions instead of positional arguments.

## Go 1.27 JSON and final signature changes

Use the standard Go 1.27.5 configuration with JSON v2 enabled. The generated
result is now jsontext.Value, the same type as encoding/json.RawMessage on
that toolchain. Disabling the jsonv2 experiment is unsupported. Typed computed
results share internal/wirejson. It calls encoding/json/v2 and explicitly
preserves deterministic map order, null collections, HTML/JS escaping and
legacy omission of scalar zero values. The single v1 option preserves the
meaning of existing omitempty tags. Native datasets still use Session rowset
for cursor ownership, exact numbers, limits and finalization.

V2 decoding matches field case exactly. Strict input contracts also reject
unknown fields, duplicate names, trailing data and invalid UTF-8. Private
CLOUD_IDENTITY text retains repeated keys for inspection. Ambiguous array
counts stay unavailable. Numeric consumer tests using Decoder.UseNumber
exercise the independent v1 reader against the SDK output.

* Pass ClassifiedRequest to ReadObjectPrivilegeGrants, ReadColumnPrivilegeGrants
  and ReadRoleMemberships. Put the observed release in Options.OracleRelease.
* Pass RACRequest to memory.ReadRAC. Use memory.PDBStatement and DecodePDB
  with ParameterOptions. DirectPDBStatement and DecodeDirectPDB are the raw
  parameter and PDBOptions forms for an already selected source.
* Pass CountOptions{} as the third argument to objects.CountStatement for
  a plain count. TableAccessStatsWithLimit variants keep an explicit positive
  limit or rowset.UnlimitedRows. Zero is invalid on that path.
* SessionAuthentication selectors use ForRelease instead of WithVersion.
* Use instances.Inventory, registry.Components and services.Definitions
  families instead of unnamed Read, Decode or Statement. The service
  release selector is DefinitionsRequestForRelease. The edition choice is
  in its Options. Use memory.ParameterStatement for SQL and binds and
  DecodeParameter for configured memory.
* Use ReadViewCollation and DecodeViewCollation with the singular
  ViewCollationStatement, ViewCollationRows and ViewCollationJSON family.
* Replace CollectRAC with ReadRAC and RACRequest. The admitted plan validates
  the full transport before preserving independently valid aggregate metrics.

Generation checks each package-level native Rows method against its matching
Statement, Decode and Read names, including the release or limit suffix.
A hand-written JSON collision in a different source file also fails generation.
