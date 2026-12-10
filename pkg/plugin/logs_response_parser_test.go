package plugin

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogsTimeColumnShowsMilliseconds(t *testing.T) {
	parser := NewLogsResponseParser(&Datasource{})
	entries := []LogEntry{{
		ID:        "1",
		Timestamp: time.Date(2026, 12, 9, 14, 54, 35, 396_000_000, time.UTC),
		Body:      "request completed",
		Severity:  "INFO",
		Labels:    json.RawMessage(`{}`),
	}}

	frames := parser.createLogsDataFrames(entries, "A", "service:go-greeting")

	require.Len(t, frames, 1)
	timeField, _ := frames[0].FieldByName("timestamp")
	require.NotNil(t, timeField)
	assert.Equal(t, "time:YYYY-MM-DD HH:mm:ss.SSS", timeField.Config.Unit)
}
