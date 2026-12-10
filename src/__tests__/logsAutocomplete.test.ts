import { applyLogsSuggestion } from '../utils/autocomplete/logsSuggestionEdit';
import { parseLogsQuery } from '../utils/autocomplete/parser';
import { asList, logsSampleQuery } from '../hooks/useQueryAutocomplete';
import { LogsCompletionItemProvider } from '../utils/autocomplete/logsCompletionProvider';
import { groupSuggestions } from '../utils/autocomplete/suggestions';
import { CompletionItem } from '../types';

const service = (name: string): CompletionItem => ({ label: name, insertText: name, kind: 'logs_service' });

describe('picking a logs suggestion', () => {
  it('adds a value after the facet name already typed', () => {
    // Given "service:" typed and the cursor after it
    // When the user picks a service
    const result = applyLogsSuggestion('service:', 8, service('go-greeting'));

    // Then the facet name is not repeated
    expect(result).toEqual({ query: 'service:go-greeting', cursor: 19 });
  });

  it('replaces the part of the value already typed', () => {
    expect(applyLogsSuggestion('env:prod service:go-gr', 22, service('go-greeting')).query).toBe(
      'env:prod service:go-greeting'
    );
  });

  it('adds a value inside a group', () => {
    expect(applyLogsSuggestion('service:(go-greeting OR ', 24, service('java-checkout')).query).toBe(
      'service:(go-greeting OR java-checkout'
    );
  });

  it('adds the facet name when it is not typed', () => {
    expect(applyLogsSuggestion('env:prod go', 11, service('go-greeting')).query).toBe('env:prod service:go-greeting');
  });

  it('replaces the attribute value already typed', () => {
    const item: CompletionItem = { label: 'd6b9fe2c', insertText: 'd6b9fe2c', kind: 'logs_tag_value' };
    expect(applyLogsSuggestion('@otel.trace_id:d6b', 18, item).query).toBe('@otel.trace_id:d6b9fe2c');
  });
});

describe('the facet whose values are suggested', () => {
  it('is the whole attribute name', () => {
    // Given an attribute typed with its colon
    const query = 'service:java-checkout @otel.trace_id:';

    // When the editor works out what to suggest
    const context = parseLogsQuery(query, query.length);

    // Then it asks for values of @otel.trace_id, not trace_id
    expect(context.contextType).toBe('logs_tag_value');
    expect(context.nearestFacet).toBe('@otel.trace_id');
  });

  it('is the tag name', () => {
    const query = 'kube_namespace:obs';
    expect(parseLogsQuery(query, query.length).nearestFacet).toBe('kube_namespace');
  });
});

describe('attribute value suggestions', () => {
  const suggestionsFor = (query: string) => {
    // Given the values the backend returned for @otel.trace_id
    const provider = new LogsCompletionItemProvider();
    provider.updateTagValues('@otel.trace_id', ['d6b9fe2c', '055be83d']);

    // When the editor asks what to suggest at the end of the query
    return provider
      .getContextSpecificSuggestions(query, query.length, parseLogsQuery(query, query.length))
      .map((item) => item.label);
  };

  it('offers the values once the attribute is typed', () => {
    expect(suggestionsFor('@otel.trace_id:')).toEqual(expect.arrayContaining(['d6b9fe2c', '055be83d']));
  });

  it('are not listed under Metrics', () => {
    const items: CompletionItem[] = [{ label: 'd6b9fe2c', kind: 'logs_tag_value' }];
    expect(groupSuggestions(items).map((group) => group.label)).not.toContain('Metrics');
  });

  it('offers the values matching what is typed', () => {
    expect(suggestionsFor('@otel.trace_id:d6')).toEqual(['d6b9fe2c']);
  });
});

describe('attribute name suggestions', () => {
  it('offer an attribute matching what is typed, and replace it whole', () => {
    // Given the attribute names the backend found
    const provider = new LogsCompletionItemProvider();
    provider.updateFields(['service', '@otel.trace_id', '@k8s.pod.name']);

    // When part of an attribute name is typed
    const query = 'service:java-checkout @otel.trac';
    const items = provider.getContextSpecificSuggestions(query, query.length, parseLogsQuery(query, query.length));

    // Then the attribute is offered, and picking it completes the name
    const item = items.find((i) => i.label === '@otel.trace_id:');
    expect(item).toBeDefined();
    expect(applyLogsSuggestion(query, query.length, item!).query).toBe('service:java-checkout @otel.trace_id:');
  });
});

describe('suggestions from the backend', () => {
  it('are none when the backend sends no list', () => {
    expect(asList(null)).toEqual([]);
    expect(asList(undefined)).toEqual([]);
    expect(asList({ error: 'failed' })).toEqual([]);
  });

  it('are the values the backend sends', () => {
    expect(asList(['go-greeting', 'java-checkout'])).toEqual(['go-greeting', 'java-checkout']);
  });
});

describe('the lines attribute names are learnt from', () => {
  it('match the query typed so far, without the word being typed', () => {
    expect(logsSampleQuery('service:java-checkout @otel.trac', 32)).toBe('service:java-checkout');
    expect(logsSampleQuery('service:java-checkout AND @otel', 30)).toBe('service:java-checkout');
    expect(logsSampleQuery('@otel', 5)).toBe('');
  });
});
