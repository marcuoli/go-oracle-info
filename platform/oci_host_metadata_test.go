package platform

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

type ociHostExecFunc func(context.Context, session.Statement) error

func (f ociHostExecFunc) Exec(ctx context.Context, statement session.Statement, _ session.ExecOptions) (sql.Result, error) {
	return nil, f(ctx, statement)
}

func testOCIHostRequest(t *testing.T) OCIHostMetadataRequest {
	t.Helper()
	ref, err := reference.NewReference("unit", "platform", "oci_host_metadata", 1)
	if err != nil {
		t.Fatal(err)
	}
	return OCIHostMetadataRequest{
		Enabled: true, OracleVersion: "19.21.0.0.0", InstanceID: 2, ContainerID: 3, Reference: ref,
	}
}

func TestOCIHostMetadataAdmission(t *testing.T) {
	request := testOCIHostRequest(t)
	var typedNil ociHostExecFunc
	if got, err := ReadOCIHostMetadata(t.Context(), typedNil, request); err != nil || got.State != OCIHostMetadataUnavailable {
		t.Fatalf("typed-nil executor = %#v, %v", got, err)
	}
	for _, test := range []struct {
		version string
		enabled bool
		want    OCIHostMetadataState
	}{
		{"19.21", false, OCIHostMetadataDisabled},
		{"9.2.0.8", true, OCIHostMetadataUnsupported},
		{"10.1", true, OCIHostMetadataUnsupported},
		{"10.2.0.5", true, OCIHostMetadataUnsupported},
		{"11.1", true, OCIHostMetadataUnsupported},
		{"11.2.0.4", true, OCIHostMetadataUnsupported},
		{"12.0", true, OCIHostMetadataUnsupported},
		{"26.0", true, OCIHostMetadataUnsupported},
		{"19", true, OCIHostMetadataUnsupported},
		{"12.1", true, OCIHostMetadataUnavailable},
		{"12.2", true, OCIHostMetadataUnavailable},
		{"18.4", true, OCIHostMetadataUnavailable},
		{"19.21", true, OCIHostMetadataUnavailable},
		{"21.3", true, OCIHostMetadataUnavailable},
		{"23.4", true, OCIHostMetadataUnavailable},
		{"23.26", true, OCIHostMetadataUnavailable},
	} {
		t.Run(test.version, func(t *testing.T) {
			request.OracleVersion, request.Enabled = test.version, test.enabled
			calls := 0
			reader := ociHostExecFunc(func(_ context.Context, stmt session.Statement) error {
				calls++
				setMetadataOutputs(stmt, [3]int64{1, 0, 0})
				return nil
			})
			got, err := ReadOCIHostMetadata(t.Context(), reader, request)
			wantCalls := 0
			if test.want == OCIHostMetadataUnavailable {
				wantCalls = 1
			}
			if err != nil || calls != wantCalls || got.State != test.want {
				t.Fatalf("admission = %#v, %v; calls=%d", got, err, calls)
			}
		})
	}
}

func setMetadataOutputs(stmt session.Statement, values [3]int64) {
	for i, value := range values {
		*stmt.Args[i+4].(sql.Out).Dest.(*int64) = value
	}
}

func TestOCIHostMetadataExecution(t *testing.T) {
	request := testOCIHostRequest(t)
	request.ContainerID = 0
	regionIndex := int64(slices.Index(ociHostRegions, "sa-vinhedo-1") + 1)
	shapeIndex := int64(slices.Index(ociHostShapes, "VM.Standard.A1.Flex") + 1)
	if regionIndex == 0 || shapeIndex == 0 || !ValidOCIHostShape("VM.Standard.A1.Flex") ||
		ValidOCIHostShape("vm.standard.a1.flex") || ValidOCIHostShape("VM.Standard.NotAnOracleShape") {
		t.Fatal("reviewed values are missing or the shape validator is too broad")
	}
	var calls int
	executor := ociHostExecFunc(func(ctx context.Context, stmt session.Statement) error {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 8*time.Second ||
			stmt.Text != OCIHostMetadataStatement() || stmt.Reference != request.Reference ||
			len(stmt.Args) != 7 || stmt.Args[0] != 2 || stmt.Args[1] != 0 ||
			strings.Count(stmt.Text, "http://") != 2 ||
			len(stmt.Args[2].(string)) > 4000 || len(stmt.Args[3].(string)) > 4000 {
			t.Fatal("invalid fixed statement, scope, bounds, or deadline")
		}
		for _, required := range []string{
			"169.254.169.254/opc/v2/instance/canonicalRegionName", "169.254.169.254/opc/v2/instance/shape",
			"IF proxy IS NOT NULL THEN RETURN", "SET_FOLLOW_REDIRECT(req, 0)", "SET_COOKIE_SUPPORT(req, FALSE)",
			"SET_PERSISTENT_CONN_SUPPORT(req, FALSE)", "'Authorization', 'Bearer Oracle'",
			"BEGIN_REQUEST(url, 'GET', 'HTTP/1.1')", "READ_RAW(resp, chunk, 65 - total)", "total + amount > 64",
			"SET_TRANSFER_TIMEOUT(2)", "SET_TRANSFER_TIMEOUT(old_timeout)", "END_REQUEST(req)", "END_RESPONSE(resp)",
			"request_open := FALSE;\n    resp := SYS.UTL_HTTP.GET_RESPONSE(req);",
		} {
			if !strings.Contains(stmt.Text, required) {
				t.Fatalf("missing fixed-block protection %q", required)
			}
		}
		setMetadataOutputs(stmt, [3]int64{3, regionIndex, shapeIndex})
		return nil
	})
	result, err := ReadOCIHostMetadata(t.Context(), executor, request)
	want := OCIHostMetadata{State: OCIHostMetadataObserved, Region: "sa-vinhedo-1", Shape: "VM.Standard.A1.Flex", InstanceID: 2}
	if err != nil || result != want || calls != 1 {
		t.Fatalf("observation = %#v, %v; calls=%d", result, err, calls)
	}
}

func TestOCIHostMetadataWithholdsFailedEvidence(t *testing.T) {
	request := testOCIHostRequest(t)
	for _, test := range []struct {
		name   string
		values [3]int64
		cause  error
		want   OCIHostMetadataState
		err    error
	}{
		{"ACL denied", [3]int64{2, 0, 0}, nil, OCIHostMetadataDenied, nil},
		{"proxy or missing field", [3]int64{1, 0, 0}, nil, OCIHostMetadataUnavailable, nil},
		{"wrong physical scope", [3]int64{4, 0, 0}, nil, OCIHostMetadataUnavailable, ErrOCIHostMetadataScope},
		{"cleanup", [3]int64{5, 0, 0}, nil, OCIHostMetadataUnavailable, ErrOCIHostMetadataCleanup},
		{"unchanged output", [3]int64{}, nil, OCIHostMetadataUnavailable, ErrOCIHostMetadataRead},
		{"unknown index", [3]int64{3, 1, 999999}, nil, OCIHostMetadataUnavailable, ErrOCIHostMetadataRead},
		{"incoherent output", [3]int64{2, 1, 1}, nil, OCIHostMetadataUnavailable, ErrOCIHostMetadataRead},
		{"driver deadline", [3]int64{3, 1, 1}, errors.Join(context.DeadlineExceeded, errors.New("raw driver detail")), OCIHostMetadataUnavailable, context.DeadlineExceeded},
		{"driver permission", [3]int64{3, 1, 1}, errors.New("ORA-01031: raw driver detail"), OCIHostMetadataDenied, ErrOCIHostMetadataRead},
		{"mixed access and cleanup", [3]int64{3, 1, 1}, errors.Join(errors.New("ORA-01031: raw driver detail"), errors.New("cleanup")), OCIHostMetadataUnavailable, ErrOCIHostMetadataRead},
	} {
		t.Run(test.name, func(t *testing.T) {
			executor := ociHostExecFunc(func(_ context.Context, stmt session.Statement) error {
				setMetadataOutputs(stmt, test.values)
				return test.cause
			})
			got, err := ReadOCIHostMetadata(t.Context(), executor, request)
			if !errors.Is(err, test.err) || got != (OCIHostMetadata{State: test.want}) ||
				(err != nil && strings.Contains(err.Error(), "raw driver detail")) {
				t.Fatalf("failure = %#v, %v", got, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	executor := ociHostExecFunc(func(_ context.Context, stmt session.Statement) error {
		setMetadataOutputs(stmt, [3]int64{3, 1, 1})
		cancel()
		return nil
	})
	if result, err := ReadOCIHostMetadata(ctx, executor, request); !errors.Is(err, context.Canceled) || result.Region != "" {
		t.Fatalf("cancelled result = %#v, %v", result, err)
	}
	request.InstanceID = 0
	if _, err := ReadOCIHostMetadata(t.Context(), executor, request); !errors.Is(err, ErrOCIHostMetadataScope) {
		t.Fatalf("bad scope = %v", err)
	}
}
