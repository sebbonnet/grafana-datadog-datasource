package plugin

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogsVolumeAsksDatadogToCountEveryMatchingLine(t *testing.T) {
	// Given Explore's volume query over an hour, with a one-minute interval
	from := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	timeRange := backend.TimeRange{From: from, To: from.Add(time.Hour)}

	// When the plugin builds the Datadog request
	body := logsVolumeRequest("service:web", []string{"main"}, timeRange, time.Minute)

	// Then it asks the aggregate API for a count per minute and status over the whole range,
	// instead of counting the log lines fetched for display
	got, err := json.Marshal(body)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"compute": [{"aggregation": "count", "type": "timeseries", "interval": "60000ms"}],
		"filter": {"from": "1796914800000", "to": "1796918400000", "query": "service:web", "indexes": ["main"]},
		"group_by": [{"facet": "status", "limit": 10}]
	}`, string(got))
}

func TestLogsVolumeSearchesAllLogsWhenTheQueryIsEmpty(t *testing.T) {
	// Given a volume query with an empty search
	now := time.Now()

	// When the plugin builds the Datadog request
	body := logsVolumeRequest("", nil, backend.TimeRange{From: now.Add(-time.Hour), To: now}, time.Minute)

	// Then it searches all logs
	assert.Equal(t, "*", *body.Filter.Query)
}

func TestLogsVolumeShowsOneSeriesPerStatusLabelledAsALevel(t *testing.T) {
	// Given Datadog's counts for two statuses, with points out of order
	var resp datadogV2.LogsAggregateResponse
	require.NoError(t, json.Unmarshal([]byte(`{"data": {"buckets": [
		{"by": {"status": "info"}, "computes": {"c0": [
			{"time": "2026-12-10T16:09:00.000Z", "value": 4},
			{"time": "2026-12-10T16:08:00.000Z", "value": 10}
		]}},
		{"by": {"status": "error"}, "computes": {"c0": [
			{"time": "2026-12-10T16:08:00.000Z", "value": 2}
		]}}
	]}}`), &resp))

	// When the plugin turns them into frames for Explore's volume query "log-volume-A"
	frames := logsVolumeFrames(resp, "log-volume-A", time.Minute)

	// Then there is one time series per status, labelled "level" as Explore expects,
	// named after the query Explore sent, with the counts in time order
	require.Len(t, frames, 2)
	assert.Equal(t, "log-volume-A", frames[0].RefID)
	assert.Equal(t, "error", frames[0].Fields[1].Labels["level"])
	assert.Equal(t, "info", frames[1].Fields[1].Labels["level"])
	assert.Equal(t, time.Date(2026, 12, 10, 16, 8, 0, 0, time.UTC), frames[1].Fields[0].At(0))
	assert.Equal(t, 10.0, frames[1].Fields[1].At(0))
	assert.Equal(t, 4.0, frames[1].Fields[1].At(1))
}

func TestLogsVolumeIsAnEmptySeriesWhenNoLinesMatch(t *testing.T) {
	// Given Datadog found no matching log lines
	resp := datadogV2.LogsAggregateResponse{}

	// When the plugin turns the answer into frames for query "A"
	frames := logsVolumeFrames(resp, "A", 0)

	// Then Explore gets one empty series, named as the volume of query A
	require.Len(t, frames, 1)
	assert.Equal(t, "log-volume-A", frames[0].RefID)
	assert.Equal(t, 0, frames[0].Rows())
}

func TestLogsVolumeTellsGrafanaTheBucketSize(t *testing.T) {
	// Given Datadog counted a single one-minute bucket
	var resp datadogV2.LogsAggregateResponse
	require.NoError(t, json.Unmarshal([]byte(`{"data": {"buckets": [
		{"by": {"status": "info"}, "computes": {"c0": [{"time": "2026-12-10T16:08:00.000Z", "value": 10}]}}
	]}}`), &resp))

	// When the plugin turns it into a frame for Explore
	frames := logsVolumeFrames(resp, "log-volume-A", time.Minute)

	// Then the time field gives the bucket size in milliseconds, as Loki's volume does,
	// so Grafana draws the bar one minute wide rather than guessing from a single point
	require.Len(t, frames, 1)
	require.NotNil(t, frames[0].Fields[0].Config)
	assert.Equal(t, 60000.0, frames[0].Fields[0].Config.Interval)
}

func TestLogsVolumeBucketsAreReadable(t *testing.T) {
	at := func(span time.Duration) backend.TimeRange {
		from := time.Date(2026, 12, 10, 16, 55, 0, 0, time.UTC)
		return backend.TimeRange{From: from, To: from.Add(span)}
	}

	// Given the interval Explore asks for, the plugin keeps it while it gives at most
	// 120 bars, and otherwise uses the next coarser round bucket size
	assert.Equal(t, time.Second, logsVolumeInterval(time.Second, at(time.Minute)), "1s over a minute")
	assert.Equal(t, 10*time.Second, logsVolumeInterval(time.Second, at(20*time.Minute)), "1s over 20 minutes")
	assert.Equal(t, time.Minute, logsVolumeInterval(time.Minute, at(time.Hour)), "1m over an hour")
	assert.Equal(t, 30*time.Minute, logsVolumeInterval(time.Minute, at(24*time.Hour)), "1m over a day")

	// And it never asks Datadog for buckets under a second, even when Explore sends none
	assert.Equal(t, time.Second, logsVolumeInterval(200*time.Millisecond, at(10*time.Second)))
	assert.Equal(t, time.Second, logsVolumeInterval(0, at(10*time.Second)))
}
