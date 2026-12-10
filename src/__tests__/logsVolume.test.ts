import { DataQueryRequest, DataSourceInstanceSettings, SupplementaryQueryType } from '@grafana/data';
import { DataSource } from '../datasource';
import { MyDataSourceOptions, MyQuery } from '../types';

jest.mock('../utils/variableInterpolation', () => ({
  variableInterpolationService: { interpolateQuery: (query: unknown) => ({ ...(query as object) }) },
}));

describe('logs volume in Explore', () => {
  const datasource = new DataSource({
    id: 1,
    uid: 'datadog',
    type: 'wasilak-datadog-datasource',
    name: 'Datadog',
    jsonData: {},
  } as unknown as DataSourceInstanceSettings<MyDataSourceOptions>);

  const logsQuery: MyQuery = { refId: 'A', queryType: 'logs', logQuery: 'service:web' };

  it('sends the volume query to the backend as a logs-volume query', () => {
    // Given Explore asks for the logs volume of a logs query
    const request = { targets: [logsQuery], scopedVars: {} } as unknown as DataQueryRequest<MyQuery>;
    const volumeRequest = datasource.getSupplementaryRequest(SupplementaryQueryType.LogsVolume, request)!;

    // When Grafana prepares the volume query for the backend
    const sent = datasource.applyTemplateVariables(volumeRequest.targets[0], {});

    // Then it still asks the backend for the histogram, not for log lines
    expect(sent.refId).toBe('log-volume-A');
    expect(sent.queryType).toBe('logs-volume');
  });

  it('still sends a plain logs query as a logs query', () => {
    // Given a logs query, and one with no type but a log search
    const untyped: MyQuery = { refId: 'B', logQuery: 'service:web' };

    // When Grafana prepares them for the backend
    // Then both ask for log lines
    expect(datasource.applyTemplateVariables(logsQuery, {}).queryType).toBe('logs');
    expect(datasource.applyTemplateVariables(untyped, {}).queryType).toBe('logs');
  });
});
