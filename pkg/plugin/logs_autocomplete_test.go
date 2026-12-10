package plugin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogsFacetValuesAsksDatadogForEveryValueOfTheFacet(t *testing.T) {
	// Given the editor wants values for an attribute
	// When the plugin builds the Datadog request
	body, err := json.Marshal(logsFacetValuesRequest("@otel.trace_id"))
	require.NoError(t, err)

	// Then it counts the last day's log lines grouped by that facet, rather than
	// reading a sample of lines
	assert.JSONEq(t, `{
		"compute": [{"aggregation": "count"}],
		"filter": {"from": "now-24h", "to": "now", "query": "*"},
		"group_by": [{"facet": "@otel.trace_id", "limit": 100}]
	}`, string(body))
}

func TestLogsFacetValuesKeepDatadogsOrderWithoutBlanksOrRepeats(t *testing.T) {
	// Given Datadog's buckets, most frequent first
	resp := aggregateBuckets(t, `[
		{"by": {"service": "go-greeting"}},
		{"by": {"service": "java-checkout"}},
		{"by": {"service": ""}},
		{"by": {"service": "go-greeting"}},
		{"by": {}},
		{"by": {"service": "level-proof"}}
	]`)

	// When the plugin lists the values
	values := logsFacetValues(resp, "service")

	// Then each value appears once, in Datadog's order
	assert.Equal(t, []string{"go-greeting", "java-checkout", "level-proof"}, values)
}

func TestLogsFacetValuesAreAnEmptyListWhenNothingMatches(t *testing.T) {
	// Given a facet no log line has
	for name, resp := range map[string]datadogV2.LogsAggregateResponse{
		"no buckets": aggregateBuckets(t, `[]`),
		"no data":    {},
	} {
		// When the plugin lists the values
		body, err := json.Marshal(logsFacetValues(resp, "@otel.trace_id"))
		require.NoError(t, err)

		// Then the editor receives an empty list, not null
		assert.Equal(t, "[]", string(body), name)
	}
}

func aggregateBuckets(t *testing.T, buckets string) datadogV2.LogsAggregateResponse {
	t.Helper()
	var resp datadogV2.LogsAggregateResponse
	require.NoError(t, json.Unmarshal([]byte(`{"data": {"buckets": `+buckets+`}}`), &resp))
	return resp
}

func TestLogsFacetNamesAreTheReservedFacetsThenEveryAttributeFound(t *testing.T) {
	// Given recent log lines with flat, nested and list attributes
	var resp datadogV2.LogsListResponse
	require.NoError(t, json.Unmarshal([]byte(`{"data": [
		{"attributes": {"attributes": {"otel": {"trace_id": "d6b9"}, "level": "INFO"}}},
		{"attributes": {"attributes": {"k8s": {"pod": {"name": "web-1"}}, "tags": ["a", "b"], "level": "WARN"}}},
		{"attributes": {}}
	]}`), &resp))

	// When the plugin lists the names to suggest
	names := logsFacetNames(resp)

	// Then they are the reserved facets, then each attribute once, named as in a Datadog search
	assert.Equal(t, []string{
		"host", "service", "source", "status",
		"@k8s.pod.name", "@level", "@otel.trace_id", "@tags",
	}, names)
}

func TestLogsFieldValuesAreReusedForThirtySeconds(t *testing.T) {
	// Given service values fetched moments ago
	d := &Datasource{logsAutocompleteCache: map[string]*LogsAutocompleteCacheEntry{}}
	d.SetCachedLogsAutocompleteEntry("logs_field_values_service", []string{"go-greeting", "java-checkout"})

	// When the editor asks for them again
	var got *backend.CallResourceResponse
	sender := backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error { got = r; return nil })
	err := d.LogsFieldValuesHandler(context.Background(), &backend.CallResourceRequest{Path: "autocomplete/logs/field-values/service"}, sender)

	// Then they come back without asking Datadog again
	require.NoError(t, err)
	assert.Equal(t, 200, got.Status)
	assert.JSONEq(t, `["go-greeting", "java-checkout"]`, string(got.Body))
}

func TestLogsFieldsLearnNamesFromTheLinesOfTheTypedQuery(t *testing.T) {
	// Given the editor sends the query typed so far
	url := "/api/datasources/uid/dd/resources/autocomplete/logs/fields?query=service%3Ajava-checkout"

	// Then the names come from the lines matching it, or from all logs when there is none
	assert.Equal(t, "service:java-checkout", logsFieldsQuery(url))
	assert.Equal(t, "*", logsFieldsQuery("/api/datasources/uid/dd/resources/autocomplete/logs/fields"))
	assert.Equal(t, "*", logsFieldsQuery("/api/datasources/uid/dd/resources/autocomplete/logs/fields?query=%20"))
}
